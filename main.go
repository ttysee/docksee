//go:build linux

// docksee is a terminal UI: see what is wrong with Docker on this machine at a
// glance. It only reads.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ttysee/docksee/internal/dock"
	"github.com/ttysee/docksee/internal/ui"
)

var version = "prototype"

const usageText = `docksee - see what your Docker containers are doing. It only reads.

Usage:
  docksee [flags]

Examples:
  sudo docksee                       the dashboard
  sudo docksee --check               print one reading; the exit status says if all is well
  sudo docksee --check >/dev/null || echo "look at Docker"

Flags:
      --check         print the state once and exit: 0 no warnings, 1 warnings,
                      2 Docker could not be read (notes are not warnings)
      --status        the same, but the exit status is 0 also with warnings
      --socket PATH   the Docker socket (default /var/run/docker.sock)
      --version       print the version and exit
  -h, --help          show this help

docksee shows containers that crash, restart in a loop or are unhealthy, ports
that other machines can reach, containers with too many rights, and what takes
space on the disk. It sends only GET requests to the Docker socket and changes
nothing.

If you are not in the docker group, run it with sudo. With sudo it can also see
how big the logs are. In the dashboard, press ? for the keys.
`

func main() {
	fs := flag.NewFlagSet("docksee", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	socket := fs.String("socket", dock.DefaultSocket, "")
	showVersion := fs.Bool("version", false, "")
	check := fs.Bool("check", false, "")
	status := fs.Bool("status", false, "")
	err := fs.Parse(os.Args[1:])
	if err == nil && fs.NArg() > 0 {
		err = fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	switch {
	case errors.Is(err, flag.ErrHelp):
		fmt.Print(usageText)
		return
	case err != nil:
		fmt.Fprintf(os.Stderr, "docksee: %v\nTry: docksee --help\n", err)
		os.Exit(2)
	case *showVersion:
		fmt.Println("docksee", version)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	client, err := dock.Connect(ctx, *socket)
	cancel()
	failCode, warns := 1, 0
	if *check {
		failCode = 2 // for a script "could not read" must differ from "warnings"
	}
	switch {
	case err != nil:
	case *check || *status:
		if warns, err = ui.Status(context.Background(), client, client.Version, os.Stdout); err == nil && *check && warns > 0 {
			os.Exit(1)
		}
	default:
		_, err = tea.NewProgram(ui.New(client, client.Version), tea.WithAltScreen()).Run()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "docksee:", err)
		os.Exit(failCode)
	}
}
