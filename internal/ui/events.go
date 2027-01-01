package ui

import (
	"time"

	"github.com/ttysee/docksee/internal/dock"
)

// event is something that changed between two readings while docksee was
// watching. Events are kept in memory only and start empty each time.
type event struct {
	at   time.Time
	warn bool
	text string
}

const maxEvents = 50

// changes lists what differs between two readings. A container is recognised
// by its name: "docker compose up" replaces it by a new one with the same name.
func changes(old, cur *dock.Reading) []event {
	if old == nil || cur == nil {
		return nil
	}
	var out []event
	add := func(warn bool, text string) { out = append(out, event{at: cur.At, warn: warn, text: text}) }
	before := map[string]dock.Container{}
	for _, c := range old.Containers {
		before[c.Name] = c
	}
	for _, c := range cur.Containers {
		o, known := before[c.Name]
		delete(before, c.Name)
		switch {
		case !known:
			add(false, "new: "+c.Name)
			continue
		case o.ID != c.ID:
			add(false, "replaced: "+c.Name)
			continue
		}
		was, is := o.Looping(old.At), c.Looping(cur.At)
		switch {
		case is && !was:
			add(true, "restart loop: "+c.Name)
		case is: // one line for the loop, not one for every round
		case (o.Running() || was) && !c.Running():
			bad := c.OOMKilled || c.ExitCode != 0 && c.ExitCode != 143 && c.ExitCode != 137
			text := "stopped: " + c.Name
			if c.OOMKilled {
				text = "out of memory: " + c.Name
			} else if c.State == "exited" {
				text += " (exit code " + itoa(c.ExitCode) + ")"
			}
			add(bad, text)
		case !o.Running() && c.Running():
			add(false, "started: "+c.Name)
		case c.Running() && !o.Started.Equal(c.Started):
			add(c.Restarts > o.Restarts, "restarted: "+c.Name)
		case was:
			add(false, "no longer restarting: "+c.Name)
		}
		if c.State != o.State && c.State == "paused" {
			add(false, "paused: "+c.Name)
		}
		if c.Health != o.Health && c.Running() {
			switch c.Health {
			case "unhealthy":
				add(true, "unhealthy: "+c.Name)
			case "healthy":
				add(false, "healthy: "+c.Name)
			}
		}
	}
	for _, c := range old.Containers { // in the order of the list
		if _, gone := before[c.Name]; gone {
			add(false, "removed: "+c.Name)
		}
	}
	return out
}

// record adds events and keeps the newest maxEvents. It never changes the
// slice an older Model holds.
func record(list []event, fresh ...event) []event {
	if len(fresh) == 0 {
		return list
	}
	all := append(append([]event(nil), list...), fresh...)
	return all[max(len(all)-maxEvents, 0):]
}

// eventLines lists what changed while docksee was watching, newest first.
func (m Model) eventLines(width, n int) []string {
	var out []string
	for i := len(m.events) - 1; i >= 0 && len(out) < n; i-- {
		e := m.events[i]
		st := styleText
		if e.warn {
			st = styleErr
		}
		out = append(out, " "+styleDim.Render(e.at.Local().Format("15:04:05"))+" "+st.Render(truncate(printable(e.text), max(width-11, 4))))
	}
	return out
}
