package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"text/tabwriter"
	"time"

	"github.com/ttysee/docksee/internal/dock"
)

// Status reads Docker once and prints what the dashboard would show. It returns
// the number of warnings; an error means that the picture is not complete.
func Status(ctx context.Context, src Source, version string, asJSON bool, w io.Writer) (int, error) {
	r, err := src.Read(ctx)
	if err != nil {
		return 0, err
	}
	d, err := src.ReadDisk(ctx)
	if err != nil {
		return 0, err
	}
	notices := dock.Judge(r, d)
	warns := 0
	for _, n := range notices {
		if n.Warn {
			warns++
		}
	}
	if asJSON {
		return warns, writeJSON(w, version, r, d, notices)
	}
	writeTable(w, version, r, notices, warns)
	return warns, nil
}

func writeTable(w io.Writer, version string, r *dock.Reading, notices []dock.Notice, warns int) {
	fmt.Fprintf(w, "Docker:     %s\n", printable(version))
	fmt.Fprintf(w, "Containers: %d\n", len(r.Containers))
	fmt.Fprintf(w, "Attention:  %s, %s\n\n", plural(warns, "warning", "warnings"), plural(len(notices)-warns, "note", "notes"))
	if len(r.Containers) > 0 {
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "NAME\tSTATE\tPORTS\tIMAGE")
		for _, c := range r.Containers {
			ports := ""
			for i, p := range mergePorts(c) {
				if i > 0 {
					ports += ", "
				}
				ports += itoa(p.HostPort) + " (" + reachText(p.Port) + ")"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", printable(c.Name), shortState(c, r.At), printable(orDash(ports)), printable(c.Image))
		}
		tw.Flush()
		fmt.Fprintln(w)
	}
	if len(notices) == 0 {
		fmt.Fprintln(w, "Nothing needs attention.")
		return
	}
	fmt.Fprintln(w, "Needs attention:")
	for _, n := range notices {
		mark := "  - "
		if n.Warn {
			mark = "  ! "
		}
		fmt.Fprintln(w, mark+printable(n.String()))
	}
}

type jsonPort struct {
	HostIP        string `json:"host_ip"`
	HostPort      int    `json:"host_port"`
	ContainerPort int    `json:"container_port"`
	Protocol      string `json:"protocol"`
	Reach         string `json:"reach"` // all, one or local
}

type jsonContainer struct {
	Name          string     `json:"name"`
	ID            string     `json:"id"`
	Image         string     `json:"image"`
	Project       string     `json:"compose_project,omitempty"`
	State         string     `json:"state"`
	Health        string     `json:"health,omitempty"`
	StartedAt     string     `json:"started_at,omitempty"`
	ExitCode      int        `json:"exit_code"`
	OOMKilled     bool       `json:"oom_killed"`
	Restarts      int        `json:"restarts"`
	RestartPolicy string     `json:"restart_policy"`
	Privileged    bool       `json:"privileged"`
	DockerSocket  bool       `json:"docker_socket"`
	Root          bool       `json:"starts_as_root"`
	LogDriver     string     `json:"log_driver"`
	LogSize       *int64     `json:"log_size,omitempty"` // missing when docksee may not look
	Ports         []jsonPort `json:"ports"`
}

type jsonItem struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

type jsonDisk struct {
	ImagesSize    int64      `json:"images_size"`
	VolumesSize   int64      `json:"volumes_size"`
	CacheSize     int64      `json:"build_cache_size"`
	UnusedImages  []jsonItem `json:"unused_images"`
	UnusedVolumes []jsonItem `json:"unused_volumes"`
	Free          *int64     `json:"free,omitempty"` // missing when the file system cannot be seen
	Total         *int64     `json:"total,omitempty"`
}

type jsonNotice struct {
	Level     string `json:"level"`
	Container string `json:"container,omitempty"`
	Text      string `json:"text"`
}

func jsonItems(list []dock.Item) []jsonItem {
	out := []jsonItem{}
	for _, x := range list {
		out = append(out, jsonItem{x.Name, x.Size})
	}
	return out
}

func writeJSON(w io.Writer, version string, r *dock.Reading, d *dock.Disk, notices []dock.Notice) error {
	out := struct {
		Docker     string          `json:"docker_version"`
		At         string          `json:"read_at"`
		Containers []jsonContainer `json:"containers"`
		Disk       jsonDisk        `json:"disk"` // all sizes in bytes
		Attention  []jsonNotice    `json:"attention"`
	}{
		Docker: version, At: r.At.UTC().Format(time.RFC3339), Containers: []jsonContainer{}, Attention: []jsonNotice{},
		Disk: jsonDisk{ImagesSize: d.ImagesSize, VolumesSize: d.VolumesSize, CacheSize: d.Cache,
			UnusedImages: jsonItems(d.UnusedImages), UnusedVolumes: jsonItems(d.UnusedVolumes)},
	}
	if d.Total > 0 {
		out.Disk.Free, out.Disk.Total = &d.Free, &d.Total
	}
	for _, c := range r.Containers {
		j := jsonContainer{
			Name: c.Name, ID: c.ID, Image: c.Image, Project: c.Project, State: c.State, Health: c.Health,
			ExitCode: c.ExitCode, OOMKilled: c.OOMKilled, Restarts: c.Restarts, RestartPolicy: c.Policy,
			Privileged: c.Privileged, DockerSocket: c.Socket, Root: c.Root, LogDriver: c.Log.Driver, Ports: []jsonPort{},
		}
		if c.Started.Year() > 1 { // Docker writes year 1 for "never"
			j.StartedAt = c.Started.UTC().Format(time.RFC3339)
		}
		if size := c.Log.Size; size >= 0 {
			j.LogSize = &size
		}
		for _, p := range c.Ports {
			reach := map[dock.Reach]string{dock.ReachAll: "all", dock.ReachOne: "one", dock.ReachLocal: "local"}[p.Reach()]
			j.Ports = append(j.Ports, jsonPort{p.HostIP, p.HostPort, p.ContainerPort, p.Proto, reach})
		}
		out.Containers = append(out.Containers, j)
	}
	for _, n := range notices {
		level := "info"
		if n.Warn {
			level = "warning"
		}
		out.Attention = append(out.Attention, jsonNotice{level, n.Container, n.Text})
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
