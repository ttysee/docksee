package dock

import (
	"context"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

// fine is a container that nothing is wrong with.
func fine(name string) Container {
	return Container{Name: name, State: "running", Policy: "always", Started: now.Add(-time.Hour), Log: Log{Driver: "local", Size: -1}}
}

func texts(r *Reading, d *Disk) string {
	var out []string
	for _, n := range Judge(r, d) {
		mark := "note "
		if n.Warn {
			mark = "warn "
		}
		out = append(out, mark+n.String())
	}
	return strings.Join(out, "\n")
}

func TestJudgeContainers(t *testing.T) {
	pg := func(ip string) []Port {
		return []Port{{HostIP: ip, HostPort: 5432, ContainerPort: 5432, Proto: "tcp"}}
	}
	for name, tc := range map[string]struct {
		change func(*Container)
		want   string
	}{
		"fine":             {func(c *Container) {}, ""},
		"restarting now":   {func(c *Container) { c.State, c.Restarts, c.ExitCode = "restarting", 9, 1 }, "warn x: restart loop: 9 restarts, exit code 1"},
		"up between loops": {func(c *Container) { c.Restarts, c.Started = 9, now.Add(-time.Minute) }, "warn x: restart loop: 9 restarts"},
		"recovered":        {func(c *Container) { c.Restarts = 9 }, ""},
		"oom":              {func(c *Container) { c.State, c.OOMKilled, c.ExitCode = "exited", true, 137 }, "warn x: out of memory: killed and stopped"},
		"unhealthy":        {func(c *Container) { c.Health, c.HealthOutput = "unhealthy", "refused" }, "warn x: unhealthy: refused"},
		"crashed":          {func(c *Container) { c.State, c.ExitCode = "exited", 1 }, "warn x: stopped with exit code 1"},
		"job failed":       {func(c *Container) { c.State, c.ExitCode, c.Policy = "exited", 1, "no" }, "note x: ended with exit code 1"},
		"docker stop":      {func(c *Container) { c.State, c.ExitCode = "exited", 137 }, ""},
		"open database":    {func(c *Container) { c.Ports = append(pg("0.0.0.0"), pg("::")...) }, "warn x: open on every address: port 5432 (usually PostgreSQL)"},
		"database on LAN":  {func(c *Container) { c.Ports = pg("10.0.0.5") }, "warn x: open on 10.0.0.5: port 5432 (usually PostgreSQL)"},
		"local database":   {func(c *Container) { c.Ports = append(pg("127.0.0.1"), pg("::1")...) }, ""},
		"open web":         {func(c *Container) { c.Ports = []Port{{"0.0.0.0", 443, 443, "tcp"}} }, ""},
		"privileged":       {func(c *Container) { c.Privileged = true }, "warn x: privileged: root in it is root on this machine"},
		"socket":           {func(c *Container) { c.Socket = true }, "warn x: controls Docker: it can reach docker.sock"},
		"stopped risk":     {func(c *Container) { c.State, c.Socket, c.Privileged, c.Root = "exited", true, true, true }, ""},
		"root":             {func(c *Container) { c.Root = true }, "note 1 container as root: x"},
		"no policy":        {func(c *Container) { c.Policy = "no" }, "note no start after a reboot: x"},
		"run --rm":         {func(c *Container) { c.Policy, c.AutoRemove = "no", true }, ""},
		"log":              {func(c *Container) { c.Log.Driver = "json-file" }, "note logs without a size limit: x"},
		"big log":          {func(c *Container) { c.Log = Log{Driver: "json-file", Size: 3e9} }, "warn x: its log is 3.0 GB and has no size limit"},
		"limited log":      {func(c *Container) { c.Log = Log{Driver: "json-file", MaxSize: "10m", Size: 3e9} }, ""},
	} {
		c := fine("x")
		tc.change(&c)
		if got := texts(&Reading{At: now, Containers: []Container{c}}, nil); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", name, got, tc.want)
		}
	}
}

func TestJudgeDisk(t *testing.T) {
	d := &Disk{Free: 5e9, Total: 100e9, UnusedVolumes: []Item{{Name: "a", Size: 2e9}}, VolumesUnused: 2e9,
		UnusedImages: []Item{{Name: "i", Size: 1e6}, {Name: "j", Size: 1e6}}, UnusedSize: 2e6}
	want := "warn only 5.0 GB of 100 GB free where Docker keeps its data\n" +
		"note 1 unused volume: 2.0 GB (look inside before deleting)\n" +
		"note 2 unused images: 2.0 MB"
	if got := texts(&Reading{At: now}, d); got != want {
		t.Errorf("got\n%s", got)
	}
}

func TestRoot(t *testing.T) {
	for user, want := range map[string]bool{"": true, "0": true, "root": true, "0:0": true, "root:app": true, "1000": false, "redis": false, "1000:0": false} {
		if isRoot(user) != want {
			t.Errorf("isRoot(%q) = %v", user, !want)
		}
	}
}

func TestSocketMount(t *testing.T) {
	for source, want := range map[string]bool{"/var/run/docker.sock": true, "/run/docker.sock": true, "/": true, "/run": true, "/var/run/": true, "/var": false, "": false, "/srv/run": false, "/var/lib/docker/volumes/x/_data": false} {
		if holdsSocket(source) != want {
			t.Errorf("holdsSocket(%q) = %v", source, !want)
		}
	}
}

func TestSize(t *testing.T) {
	for n, want := range map[int64]string{0: "0 B", 999: "999 B", 1000: "1.0 kB", 999999: "1.0 MB", 186383093: "186 MB", 99960000: "100 MB"} {
		if got := Size(n); got != want {
			t.Errorf("Size(%d) = %q, want %q", n, got, want)
		}
	}
}

// A container that disappears while it is being read is left out, and an old
// daemon is asked in its own API version.
func TestReadFromOldDaemon(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "d.sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	answer := func(path, body string) {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(body)) })
	}
	answer("/version", `{"Version":"20.10.24","ApiVersion":"1.41"}`)
	answer("/v1.41/containers/json", `[{"Id":"aa"},{"Id":"gone"}]`)
	answer("/v1.41/containers/aa/json", `{"Id":"aa","Name":"/web","State":{"Status":"running"},"NetworkSettings":{"Ports":{"80/tcp":[{"HostIp":"0.0.0.0","HostPort":"8080"}],"9/tcp":null}}}`)
	srv := &http.Server{Handler: mux}
	go srv.Serve(l)
	defer srv.Close()
	c, err := Connect(context.Background(), sock)
	if err != nil {
		t.Fatal(err)
	}
	r, err := c.Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Containers) != 1 || r.Containers[0].Name != "web" || len(r.Containers[0].Ports) != 1 || r.Containers[0].Ports[0].HostPort != 8080 {
		t.Fatalf("got %+v", r.Containers)
	}
}

func TestConnectSaysWhatIsWrong(t *testing.T) {
	_, err := Connect(context.Background(), filepath.Join(t.TempDir(), "none.sock"))
	if err == nil || !strings.Contains(err.Error(), "is Docker installed") {
		t.Fatalf("got %v", err)
	}
}
