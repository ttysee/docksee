package dock

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Notice is one line of "needs attention".
type Notice struct {
	Warn      bool
	Container string // "" when it is about the whole machine
	Text      string // without the container's name
}

func (n Notice) String() string {
	if n.Container == "" {
		return n.Text
	}
	return n.Container + ": " + n.Text
}

const (
	loopRestarts = 3                // this many restarts...
	loopUptime   = 10 * time.Minute // ...and up for less than this: a restart loop
	bigLog       = 1 << 30
	lowFree      = 10 // percent
)

// private lists ports of services that are rarely meant for everybody. The
// number is a convention, not a proof, so the text says "usually".
var private = map[int]string{
	1433: "SQL Server", 2375: "the Docker API", 2379: "etcd", 3306: "MySQL", 5432: "PostgreSQL",
	5672: "RabbitMQ", 5984: "CouchDB", 6379: "Redis", 8086: "InfluxDB", 9200: "Elasticsearch",
	11211: "memcached", 15672: "RabbitMQ management", 27017: "MongoDB",
}

// Private names the service that usually listens on this port, "" for others.
func (p Port) Private() string {
	if p.Proto != "tcp" {
		return ""
	}
	return private[p.ContainerPort]
}

// Judge lists what needs attention, warnings first. disk may be nil.
func Judge(r *Reading, disk *Disk) []Notice {
	var out []Notice
	warn := func(name, f string, a ...any) { out = append(out, Notice{true, name, fmt.Sprintf(f, a...)}) }
	note := func(name, f string, a ...any) { out = append(out, Notice{false, name, fmt.Sprintf(f, a...)}) }
	var unlimited, stays, root []string
	for _, c := range r.Containers {
		up := r.At.Sub(c.Started)
		looping := c.State == "restarting" || c.Running() && c.Restarts >= loopRestarts && up < loopUptime
		switch {
		case looping && c.OOMKilled:
			warn(c.Name, "restart loop: out of memory, %d restarts", c.Restarts)
		case looping:
			t := fmt.Sprintf("restart loop: %d restarts", c.Restarts)
			if c.State == "restarting" { // while it is up, Docker reports 0
				t += fmt.Sprintf(", exit code %d", c.ExitCode)
			}
			warn(c.Name, "%s", t)
		case c.OOMKilled && c.Running():
			warn(c.Name, "out of memory: a process in it was killed")
		case c.OOMKilled:
			warn(c.Name, "out of memory: killed and stopped")
		case c.State == "dead":
			warn(c.Name, "dead: Docker could not remove it")
		case c.Error != "" && !c.Running():
			warn(c.Name, "did not start: %s", c.Error)
		case c.State == "exited" && failed(c.ExitCode):
			if c.Policy == "no" { // may be a job that ran once
				note(c.Name, "ended with exit code %d", c.ExitCode)
			} else {
				warn(c.Name, "stopped with exit code %d", c.ExitCode)
			}
		case c.State == "paused":
			note(c.Name, "paused")
		}
		if c.Running() && c.Health == "unhealthy" {
			t := "unhealthy"
			if c.HealthOutput != "" {
				t += ": " + c.HealthOutput
			}
			warn(c.Name, "%s", t)
		}
		if c.Running() || c.State == "restarting" {
			for _, p := range exposed(c.Ports) {
				warn(c.Name, "open on %s: port %d (usually %s)", where(p), p.HostPort, p.Private())
			}
			if c.Privileged {
				warn(c.Name, "privileged: root in it is root on this machine")
			}
			if c.Socket {
				warn(c.Name, "controls Docker: it can reach docker.sock")
			}
			if c.Root {
				root = append(root, c.Name)
			}
			if c.Network == "host" {
				note(c.Name, "uses the host's network: docksee cannot see its ports")
			}
			if c.Policy != "always" && c.Policy != "unless-stopped" && !c.AutoRemove {
				stays = append(stays, c.Name)
			}
		}
		switch {
		case c.Log.Unlimited() && c.Log.Size >= bigLog:
			warn(c.Name, "its log is %s and has no size limit", Size(c.Log.Size))
		case c.Log.Unlimited():
			unlimited = append(unlimited, c.Name)
		}
	}
	if disk != nil {
		if disk.Total > 0 && disk.Free*100 < disk.Total*lowFree {
			warn("", "only %s of %s free where Docker keeps its data", Size(disk.Free), Size(disk.Total))
		}
		if n := len(disk.UnusedVolumes); n > 0 {
			note("", "%s: %s (look inside before deleting)", count(n, "unused volume"), Size(disk.VolumesUnused))
		}
		if n := len(disk.UnusedImages); n > 0 {
			note("", "%s: %s", count(n, "unused image"), Size(disk.UnusedSize))
		}
	}
	if len(stays) > 0 {
		note("", "no start after a reboot: %s", strings.Join(stays, ", "))
	}
	if len(root) > 0 {
		note("", "%s as root: %s", count(len(root), "container"), strings.Join(root, ", "))
	}
	if len(unlimited) > 0 {
		note("", "logs without a size limit: %s", strings.Join(unlimited, ", "))
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Warn && !out[j].Warn })
	return out
}

// failed tells a crash from a stop: 143 and 137 are what "docker stop" leaves.
func failed(code int) bool { return code != 0 && code != 143 && code != 137 }

// exposed lists the private ports that other machines may reach, one line per
// port: Docker publishes 0.0.0.0 and :: separately.
func exposed(ports []Port) []Port {
	var out []Port
	seen := map[string]bool{}
	for _, p := range ports {
		key := fmt.Sprint(p.HostPort, where(p))
		if p.Private() == "" || p.Reach() == ReachLocal || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, p)
	}
	return out
}

func where(p Port) string {
	if p.Reach() == ReachAll {
		return "every address"
	}
	return p.HostIP
}

func count(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

// Size writes bytes the way docker does, in powers of 1000.
func Size(n int64) string {
	units := []string{"B", "kB", "MB", "GB", "TB", "PB"}
	f, u := float64(n), 0
	for f >= 999.5 && u < len(units)-1 {
		f, u = f/1000, u+1
	}
	if u == 0 || f >= 99.5 {
		return fmt.Sprintf("%.0f %s", f, units[u])
	}
	return fmt.Sprintf("%.1f %s", f, units[u])
}
