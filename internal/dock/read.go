package dock

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Port is one published port.
type Port struct {
	HostIP        string
	HostPort      int
	ContainerPort int
	Proto         string
}

// Reach says from where a published port can be reached.
type Reach int

const (
	ReachLocal Reach = iota // only from this machine
	ReachOne                // on one address of this machine
	ReachAll                // on every address of this machine
)

// Reach judges the address the port is bound to.
func (p Port) Reach() Reach {
	a, err := netip.ParseAddr(p.HostIP)
	switch {
	case p.HostIP == "" || err == nil && a.Unmap().IsUnspecified():
		return ReachAll
	case err == nil && a.Unmap().IsLoopback():
		return ReachLocal
	}
	return ReachOne
}

// Log is how a container's output is kept.
type Log struct {
	Driver  string
	MaxSize string
	Size    int64 // of the current file, -1 when docksee may not look
}

// Unlimited reports whether the log can grow until the disk is full.
func (l Log) Unlimited() bool {
	return l.Driver == "json-file" && (l.MaxSize == "" || l.MaxSize == "-1")
}

// Container is what docksee knows about a container. Its environment, where
// passwords often are, is not decoded at all.
type Container struct {
	ID, Name, Image string
	Project         string // the compose project
	State           string // running, restarting, exited, paused, created, dead
	Health          string // healthy, unhealthy, starting, or "" without a check
	HealthOutput    string // what the last failed check said
	ExitCode        int
	OOMKilled       bool
	Error           string
	Started, Ended  time.Time
	Restarts        int
	Policy          string
	AutoRemove      bool
	Network         string
	Ports           []Port
	Log             Log
	Swarm           bool // a Swarm service: Swarm starts and stops it
	Privileged      bool
	Socket          bool // it can reach the Docker socket through a mount
	Root            bool // its first process starts as root of this machine
}

// Running reports whether its main process is running now.
func (c Container) Running() bool { return c.State == "running" || c.State == "paused" }

// Looping reports whether the container restarts again and again.
func (c Container) Looping(at time.Time) bool {
	return c.State == "restarting" || c.Running() && c.Restarts >= loopRestarts && at.Sub(c.Started) < loopUptime
}

// Reading is the state of all containers at one moment.
type Reading struct {
	At         time.Time
	Containers []Container
}

type apiInspect struct {
	ID           string `json:"Id"`
	Name         string
	RestartCount int
	LogPath      string
	State        struct {
		Status     string
		OOMKilled  bool
		ExitCode   int
		Error      string
		StartedAt  time.Time
		FinishedAt time.Time
		Health     *struct {
			Status string
			Log    []struct {
				ExitCode int
				Output   string
			}
		}
	}
	Config struct {
		Image  string
		User   string
		Labels map[string]string
	}
	HostConfig struct {
		NetworkMode   string
		AutoRemove    bool
		Privileged    bool
		UsernsMode    string
		RestartPolicy struct{ Name string }
		LogConfig     struct {
			Type   string
			Config map[string]string
		}
	}
	Mounts          []struct{ Source string }
	NetworkSettings struct {
		Ports map[string][]struct{ HostIp, HostPort string }
	}
}

// Read asks Docker for every container, stopped ones too.
func (c *Client) Read(ctx context.Context) (*Reading, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	var list []struct {
		ID string `json:"Id"`
	}
	if err := c.get(ctx, "/containers/json?all=1", &list); err != nil {
		return nil, err
	}
	found := make([]*Container, len(list))
	errs := make([]error, len(list))
	slots := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i := range list {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			var in apiInspect
			if errs[i] = c.get(ctx, "/containers/"+list[i].ID+"/json", &in); errs[i] == nil {
				k := in.container()
				k.Root = isRoot(in.Config.User) && (!c.rootMapped || in.HostConfig.UsernsMode == "host")
				found[i] = &k
			}
		}()
	}
	wg.Wait()
	r := &Reading{At: time.Now()}
	for i, k := range found {
		switch {
		case errors.Is(errs[i], errGone): // removed since the list was made
		case errs[i] != nil:
			return nil, errs[i]
		default:
			r.Containers = append(r.Containers, *k)
		}
	}
	sort.Slice(r.Containers, func(i, j int) bool { return r.Containers[i].Name < r.Containers[j].Name })
	return r, nil
}

func (in apiInspect) container() Container {
	c := Container{
		ID: in.ID, Name: strings.TrimPrefix(in.Name, "/"), Image: in.Config.Image,
		Project: in.Config.Labels["com.docker.compose.project"], Swarm: in.Config.Labels["com.docker.swarm.service.id"] != "",
		State: in.State.Status, ExitCode: in.State.ExitCode, OOMKilled: in.State.OOMKilled, Error: in.State.Error,
		Started: in.State.StartedAt, Ended: in.State.FinishedAt, Restarts: in.RestartCount,
		Policy: in.HostConfig.RestartPolicy.Name, AutoRemove: in.HostConfig.AutoRemove, Network: in.HostConfig.NetworkMode,
		Log: Log{Driver: in.HostConfig.LogConfig.Type, MaxSize: in.HostConfig.LogConfig.Config["max-size"], Size: -1},
	}
	c.Privileged = in.HostConfig.Privileged
	for _, m := range in.Mounts {
		c.Socket = c.Socket || holdsSocket(m.Source)
	}
	if c.Policy == "" {
		c.Policy = "no"
	}
	if h := in.State.Health; h != nil && h.Status != "none" {
		c.Health = h.Status
		if n := len(h.Log); n > 0 && h.Log[n-1].ExitCode != 0 {
			c.HealthOutput = strings.Join(strings.Fields(h.Log[n-1].Output), " ")
		}
	}
	if in.LogPath != "" {
		if st, err := os.Stat(in.LogPath); err == nil {
			c.Log.Size = st.Size()
		}
	}
	for key, binds := range in.NetworkSettings.Ports {
		num, proto, _ := strings.Cut(key, "/")
		inner, _ := strconv.Atoi(num)
		for _, b := range binds {
			outer, _ := strconv.Atoi(b.HostPort)
			c.Ports = append(c.Ports, Port{HostIP: b.HostIp, HostPort: outer, ContainerPort: inner, Proto: proto})
		}
	}
	sort.Slice(c.Ports, func(i, j int) bool {
		a, b := c.Ports[i], c.Ports[j]
		if a.HostPort != b.HostPort {
			return a.HostPort < b.HostPort
		}
		if a.Proto != b.Proto {
			return a.Proto < b.Proto
		}
		return a.HostIP < b.HostIP
	})
	return c
}

// isRoot judges the user of a container: a name or number, perhaps with a group.
// Docker has already filled in the user that the image asks for.
func isRoot(user string) bool {
	name, _, _ := strings.Cut(user, ":")
	return name == "" || name == "root" || name == "0"
}

// holdsSocket reports whether a path of this machine is the Docker socket or a
// directory with it. Mounting it read-only does not help: a socket still answers.
func holdsSocket(source string) bool {
	switch strings.TrimSuffix(source, "/") {
	case "/var/run/docker.sock", "/run/docker.sock", "/var/run", "/run", "":
		return source != ""
	}
	return false
}

// Item is a thing that takes space and that no container uses.
type Item struct {
	Name    string
	Size    int64
	ID      string   // of an image
	Tags    []string // all names of an image
	Created string   // when a volume was made: tells it from a later one of the same name
}

// Disk is what Docker keeps on the disk.
type Disk struct {
	At            time.Time
	Images        int
	ImagesSize    int64
	UnusedImages  []Item // no container uses them, not even a stopped one
	UnusedSize    int64  // what only they take; layers shared with other images are not counted
	Volumes       int
	VolumesSize   int64
	UnusedVolumes []Item
	VolumesUnused int64
	Cache         int64
	Writable      int64 // what containers wrote into their own layer
	Root          string
	Free, Total   int64 // of the file system with Root; Total 0 when it cannot be seen
}

// ReadDisk asks Docker for sizes. Docker measures every volume for this, so it
// can take long and is asked rarely.
func (c *Client) ReadDisk(ctx context.Context) (*Disk, error) {
	ctx, cancel := context.WithTimeout(ctx, sizesTimeout)
	defer cancel()
	var df struct {
		LayersSize int64
		Images     []struct {
			ID                           string `json:"Id"`
			RepoTags                     []string
			Size, SharedSize, Containers int64
		}
		Volumes []struct {
			Name      string
			CreatedAt string
			UsageData *struct{ Size, RefCount int64 }
		}
		BuildCache []struct {
			Size   int64
			Shared bool
		}
		Containers []struct{ SizeRw int64 }
	}
	if err := c.get(ctx, "/system/df", &df); err != nil {
		return nil, err
	}
	var info struct{ DockerRootDir string }
	if err := c.get(ctx, "/info", &info); err != nil {
		return nil, err
	}
	d := &Disk{At: time.Now(), Images: len(df.Images), ImagesSize: df.LayersSize, Volumes: len(df.Volumes), Root: info.DockerRootDir}
	for _, im := range df.Images {
		if im.Containers != 0 {
			continue
		}
		name := "untagged " + short(strings.TrimPrefix(im.ID, "sha256:"))
		if t := tags(im.RepoTags); len(t) > 0 {
			name = t[0]
		}
		own := im.Size - max(im.SharedSize, 0)
		d.UnusedImages = append(d.UnusedImages, Item{Name: name, Size: own, ID: im.ID, Tags: tags(im.RepoTags)})
		d.UnusedSize += own
	}
	for _, v := range df.Volumes {
		if v.UsageData == nil {
			continue
		}
		size := max(v.UsageData.Size, 0) // -1: the driver does not say
		d.VolumesSize += size
		if v.UsageData.RefCount == 0 {
			d.UnusedVolumes = append(d.UnusedVolumes, Item{Name: v.Name, Size: size, Created: v.CreatedAt})
			d.VolumesUnused += size
		}
	}
	for _, b := range df.BuildCache {
		if !b.Shared {
			d.Cache += b.Size
		}
	}
	for _, k := range df.Containers {
		d.Writable += k.SizeRw
	}
	for _, l := range [][]Item{d.UnusedImages, d.UnusedVolumes} {
		sort.SliceStable(l, func(i, j int) bool { return l[i].Size > l[j].Size })
	}
	var st syscall.Statfs_t
	if d.Root != "" && syscall.Statfs(d.Root, &st) == nil {
		d.Free, d.Total = int64(st.Bavail)*int64(st.Bsize), int64(st.Blocks)*int64(st.Bsize)
	}
	return d, nil
}

// tags drops the placeholder that old versions of Docker give for "no name".
func tags(list []string) []string {
	var out []string
	for _, t := range list {
		if t != "<none>:<none>" {
			out = append(out, t)
		}
	}
	return out
}

func short(id string) string {
	if len(id) > 12 {
		return id[:12]
	}
	return id
}
