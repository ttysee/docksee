//go:build linux

// docksee is a terminal UI: see what is wrong with Docker on this machine at a
// glance. It only reads, unless it is started with --manage.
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
	"github.com/ttysee/docksee/internal/manage"
	"github.com/ttysee/docksee/internal/ui"
)

var version = "dev"

const usageText = `docksee - see what is wrong with your Docker containers at a glance.
Nothing changes unless you say so.

Usage:
  docksee [flags]

Examples:
  sudo docksee                       look at Docker on this machine (read-only)
  sudo docksee --status              print one reading and exit (--json for scripts)
  sudo docksee --check >/dev/null    for cron and scripts: the exit status says if all is well
  sudo docksee -m                    also restart, stop and start containers and clean up

What docksee does:
  (nothing)          shows the dashboard; it only reads
  -m, --manage       also allows restarting, stopping and starting containers and
                     deleting unused images, volumes and build cache, each after you
                     confirm it; there is no way to switch it on later
      --status       prints the state once and exits, without the dashboard
      --json         the same as JSON for scripts (implies --status)
      --check        --status, and the exit status tells: 0 no warnings, 1 warnings,
                     2 it could not read Docker (notes are not warnings)

Other:
      --socket PATH  the Docker socket (default /var/run/docker.sock)
  -h, --help         show this help
      --version      print the version and exit

Without -m, docksee sends only GET requests to the Docker socket. It starts no
program, writes no file and makes no network connections.
In the dashboard, press ? for the keys and what the panels mean.

Notes:
  Without sudo it works for users in the docker group, but cannot see how big
  the logs are.
  Exit status: 0 success, 1 error, 2 wrong command line. With --check see above.
  Documentation: https://github.com/ttysee/docksee#readme
`

type options struct {
	socket              string
	status, json, check bool
	manage, version     bool
}

// newFlagSet declares every flag; the help test reads the same list.
func newFlagSet(o *options) *flag.FlagSet {
	fs := flag.NewFlagSet("docksee", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.socket, "socket", dock.DefaultSocket, "")
	fs.BoolVar(&o.status, "status", false, "")
	fs.BoolVar(&o.json, "json", false, "")
	fs.BoolVar(&o.check, "check", false, "")
	fs.BoolVar(&o.manage, "manage", false, "")
	fs.BoolVar(&o.manage, "m", false, "") // short name of --manage
	fs.BoolVar(&o.version, "version", false, "")
	return fs
}

func parseArgs(args []string) (options, error) {
	var o options
	fs := newFlagSet(&o)
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	o.status = o.status || o.json || o.check
	if o.status && o.manage {
		return o, errors.New("--status, --json and --check only read; they cannot be combined with --manage")
	}
	if fs.NArg() > 0 {
		return o, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	return o, nil
}

func main() {
	o, err := parseArgs(os.Args[1:])
	switch {
	case errors.Is(err, flag.ErrHelp):
		fmt.Print(usageText)
		return
	case err != nil:
		fmt.Fprintf(os.Stderr, "docksee: %v\nTry: docksee --help\n", err)
		os.Exit(2)
	case o.version:
		fmt.Println("docksee", version)
		return
	}
	warns, err := run(o)
	switch {
	case err != nil:
		fmt.Fprintln(os.Stderr, "docksee:", err)
		if o.check {
			os.Exit(2) // for a script "could not read" must differ from "warnings"
		}
		os.Exit(1)
	case o.check && warns > 0:
		os.Exit(1)
	}
}

// run does what the options say and returns the number of warnings of --status.
func run(o options) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client, err := dock.Connect(ctx, o.socket)
	if err != nil {
		return 0, err
	}
	if o.status {
		return ui.Status(context.Background(), client, client.Version, o.json, os.Stdout)
	}
	model := ui.New(client, client.Version)
	if o.manage {
		model = model.WithManager(manage.New(client))
	}
	_, err = tea.NewProgram(model, tea.WithAltScreen()).Run()
	return 0, err
}
