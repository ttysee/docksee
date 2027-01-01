package ui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ttysee/docksee/internal/dock"
)

func texts(list []event) string {
	var out []string
	for _, e := range list {
		mark := ""
		if e.warn {
			mark = "! "
		}
		out = append(out, mark+e.text)
	}
	return strings.Join(out, "; ")
}

func TestChanges(t *testing.T) {
	t0 := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	up := dock.Container{ID: "1", Name: "x", State: "running", Started: t0.Add(-time.Hour)}
	down := up
	down.State = "exited"
	with := func(c dock.Container, f func(*dock.Container)) []dock.Container { f(&c); return []dock.Container{c} }
	same := func(*dock.Container) {}
	loop := func(c *dock.Container) { c.State, c.Restarts = "restarting", 5 }
	for name, tc := range map[string]struct {
		old, cur []dock.Container
		want     string
	}{
		"nothing":       {with(up, same), with(up, same), ""},
		"new":           {nil, with(up, same), "new: x"},
		"removed":       {with(up, same), nil, "removed: x"},
		"replaced":      {with(up, same), with(up, func(c *dock.Container) { c.ID = "2" }), "replaced: x"},
		"crashed":       {with(up, same), with(down, func(c *dock.Container) { c.ExitCode = 1 }), "! stopped: x (exit code 1)"},
		"docker stop":   {with(up, same), with(down, func(c *dock.Container) { c.ExitCode = 143 }), "stopped: x (exit code 143)"},
		"oom":           {with(up, same), with(down, func(c *dock.Container) { c.OOMKilled = true }), "! out of memory: x"},
		"started":       {with(down, same), with(up, same), "started: x"},
		"by hand":       {with(up, same), with(up, func(c *dock.Container) { c.Started = t0 }), "restarted: x"},
		"by docker":     {with(up, same), with(up, func(c *dock.Container) { c.Started, c.Restarts = t0, 1 }), "! restarted: x"},
		"loop begins":   {with(up, same), with(up, loop), "! restart loop: x"},
		"loop goes on":  {with(up, loop), with(up, func(c *dock.Container) { c.Restarts, c.Started = 6, t0 }), ""},
		"loop stopped":  {with(up, loop), with(down, func(c *dock.Container) { c.ExitCode = 1 }), "! stopped: x (exit code 1)"},
		"unhealthy":     {with(up, same), with(up, func(c *dock.Container) { c.Health = "unhealthy" }), "! unhealthy: x"},
		"healthy again": {with(up, func(c *dock.Container) { c.Health = "unhealthy" }), with(up, func(c *dock.Container) { c.Health = "healthy" }), "healthy: x"},
		"paused":        {with(up, same), with(up, func(c *dock.Container) { c.State = "paused" }), "paused: x"},
	} {
		got := texts(changes(&dock.Reading{At: t0, Containers: tc.old}, &dock.Reading{At: t0.Add(5 * time.Second), Containers: tc.cur}))
		if got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
	c := with(up, func(c *dock.Container) { c.Restarts, c.Started = 6, t0 })
	got := texts(changes(&dock.Reading{At: t0.Add(9 * time.Minute), Containers: c}, &dock.Reading{At: t0.Add(11 * time.Minute), Containers: c}))
	if got != "no longer restarting: x" {
		t.Errorf("loop is over: %q", got)
	}
}

func TestEventsPanel(t *testing.T) {
	m := screen(120, 40)
	if strings.Contains(m.View(), "Events") {
		t.Fatal("without events there is no Events panel")
	}
	r := &dock.Reading{At: time.Now(), Containers: m.reading.Containers[:1]}
	n, _ := m.Update(readMsg{r: r})
	m = n.(Model)
	if v := m.View(); !strings.Contains(v, "Events · since docksee started") || !strings.Contains(v, "removed: zz-worker") {
		t.Fatalf("the event is not shown:\n%s", v)
	}
	// the same error twice is one event
	for _, msg := range []readMsg{{err: errors.New("gone")}, {err: errors.New("gone")}, {r: r}} {
		msg.byHand = true
		if msg.r != nil {
			msg.r.At = time.Now()
		}
		n, _ = m.Update(msg)
		m = n.(Model)
	}
	if got := texts(m.events); got != "removed: zz-worker\x1b[31m; ! Docker cannot be read; Docker can be read again" {
		t.Fatalf("got %q", got)
	}
}

func TestEventListIsBoundedAndNeverShared(t *testing.T) {
	var list, older []event
	for i := 0; i < maxEvents*2; i++ {
		list = record(list, event{text: itoa(i)})
		if i == maxEvents/2 {
			older = list
		}
	}
	if len(list) != maxEvents || list[len(list)-1].text != itoa(maxEvents*2-1) {
		t.Fatalf("%d events", len(list))
	}
	if len(older) != maxEvents/2+1 || older[0].text != "0" {
		t.Fatal("an older list was changed")
	}
}
