//go:build linux

package main

import (
	"errors"
	"flag"
	"os"
	"strings"
	"testing"
)

func TestParseArgs(t *testing.T) {
	o, err := parseArgs(nil)
	if err != nil || o.status || o.manage || o.socket != "/var/run/docker.sock" {
		t.Fatalf("the default is the read-only dashboard: %+v %v", o, err)
	}
	for _, f := range []string{"--json", "--check", "--status"} {
		if o, err := parseArgs([]string{f}); err != nil || !o.status {
			t.Errorf("%s: %+v %v", f, o, err)
		}
	}
	for _, f := range []string{"-m", "--manage"} {
		if o, err := parseArgs([]string{f}); err != nil || !o.manage {
			t.Errorf("%s: %+v %v", f, o, err)
		}
	}
	for _, args := range [][]string{{"web"}, {"-x"}, {"-m", "--status"}, {"-m", "--json"}, {"--manage", "--check"}, {"web", "-m"}} {
		if _, err := parseArgs(args); err == nil {
			t.Errorf("%v: expected an error", args)
		}
	}
	for _, h := range []string{"-h", "--help"} {
		if _, err := parseArgs([]string{h}); !errors.Is(err, flag.ErrHelp) {
			t.Errorf("%s must ask for help, got %v", h, err)
		}
	}
}

// The help and the man page are written by hand, so they must not drift from the flags.
func TestHelpAndManPageMentionEveryFlag(t *testing.T) {
	raw, err := os.ReadFile("man/docksee.1")
	if err != nil {
		t.Fatal(err)
	}
	page := strings.ReplaceAll(string(raw), `\-`, "-")
	var o options
	newFlagSet(&o).VisitAll(func(f *flag.Flag) {
		want := "--" + f.Name
		if len(f.Name) == 1 {
			want = "-" + f.Name + ","
		}
		if !strings.Contains(usageText, want) {
			t.Errorf("%s is not in the help", want)
		}
		if !strings.Contains(page, strings.TrimSuffix(want, ",")) {
			t.Errorf("%s is not in the man page", want)
		}
	})
	for _, l := range strings.Split(usageText, "\n") {
		if len(l) > 94 {
			t.Errorf("help line is too long: %q", l)
		}
	}
	for _, k := range []string{"R", "d", "e", "c", "f", "s", "r"} {
		if !strings.Contains(string(raw), "\n.B "+k+"\n") {
			t.Errorf("key %s is not in the man page", k)
		}
	}
}
