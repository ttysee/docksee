package ui

import (
	"context"
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/ttysee/docksee/internal/dock"
)

// Status reads Docker once and prints what the dashboard would show. It returns
// the number of warnings; an error means that the picture is not complete.
func Status(ctx context.Context, src Source, version string, w io.Writer) (int, error) {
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
		return 0, nil
	}
	fmt.Fprintln(w, "Needs attention:")
	for _, n := range notices {
		mark := "  - "
		if n.Warn {
			mark = "  ! "
		}
		fmt.Fprintln(w, mark+printable(n.String()))
	}
	return warns, nil
}
