package ui

import (
	"context"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ttysee/docksee/internal/dock"
	"github.com/ttysee/docksee/internal/manage"
)

// Manager is what the screen needs to change anything; manage.Docker is one.
// Without it (the default) the keys below do not exist.
type Manager interface {
	Apply(context.Context, manage.Change) manage.Result
}

// WithManager switches the screen to --manage.
func (m Model) WithManager(g Manager) Model { m.mgr = g; return m }

type dialogKind int

const (
	dlgConfirm dialogKind = iota // y / n, or type a name and Enter
	dlgPick                      // choose what to clean up
	dlgResult                    // what happened; Enter or Esc closes it
)

// dialog is the one question or answer on the screen. While it is open every
// key goes to it.
type dialog struct {
	kind    dialogKind
	title   string
	lines   []string
	want    string // the text the user has to type; "" means y / n
	typed   string
	choices []choice
	choice  int
	id      string // the container the question is about: it must still be there
	change  manage.Change
	what    string // "restarted web", for the answer and the events
	doing   string // "restarting web", while it runs
}

type choice struct {
	text string
	next dialog
}

type doneMsg struct {
	what   string
	result manage.Result
}

// manageKey handles the keys that exist only with --manage.
func (m Model) manageKey(k string) Model {
	switch k {
	case "R", "d", "e":
		r, ok := m.selected()
		if !ok {
			return m
		}
		d, no := m.containerQuestion(k, r.c)
		if no != "" {
			m.note = r.c.Name + ": " + no
			return m
		}
		m.dlg = &d
	case "c":
		return m.askClean()
	}
	return m
}

// containerQuestion prepares restart, stop or start, or says why not.
func (m Model) containerQuestion(k string, c dock.Container) (dialog, string) {
	up := c.Running() || c.State == "restarting"
	switch {
	case c.Swarm:
		return dialog{}, "belongs to a Swarm service, change it there"
	case c.State == "paused":
		return dialog{}, "is paused; docksee does not change paused containers (docker unpause)"
	case c.State == "dead" || c.State == "removing":
		return dialog{}, "is " + c.State + "; docksee cannot help here"
	case k == "e" && up:
		return dialog{}, "is running already"
	case k != "e" && !up:
		return dialog{}, "is not running (e starts it)"
	}
	var shared []string // containers that live in the network of this one
	for _, o := range m.reading.Containers {
		if o.Network == "container:"+c.ID && (o.Running() || o.State == "restarting") {
			shared = append(shared, o.Name)
		}
	}
	lines := []string{"Container " + c.Name + "  (" + c.Image + ")"}
	if c.Project != "" {
		lines = append(lines, "Compose project "+c.Project)
	}
	lines = append(lines, "")
	if len(shared) > 0 && k != "e" {
		lines = append(lines, "These containers use its network and lose it: "+strings.Join(shared, ", "), "")
	}
	d := dialog{kind: dlgConfirm, id: c.ID}
	switch k {
	case "R":
		d.title, d.what, d.doing = "Restart "+c.Name+"?", "restarted "+c.Name, "restarting "+c.Name
		d.change = manage.Change{Kind: manage.Restart, ID: c.ID}
		lines = append(lines, "It is not reachable until it is up again. docksee then looks whether it stays up.", "It starts as it was made: changes in a compose file need docker compose up.")
	case "e":
		d.title, d.what, d.doing = "Start "+c.Name+"?", "started "+c.Name, "starting "+c.Name
		d.change = manage.Change{Kind: manage.Start, ID: c.ID}
		lines = append(lines, "docksee then looks whether it stays up.")
	case "d":
		d.title, d.what, d.doing = "Stop "+c.Name+"?", "stopped "+c.Name, "stopping "+c.Name
		d.change, d.want = manage.Change{Kind: manage.Stop, ID: c.ID}, c.Name
		switch {
		case c.AutoRemove:
			lines = append(lines, "It was started with --rm: Docker DELETES it when it stops, with its unnamed volumes.")
		case c.Policy == "always":
			lines = append(lines, "The container stays and can be started again with e.", "Its restart policy is always: it also starts again when Docker restarts.")
		default:
			lines = append(lines, "The container stays and can be started again with e.")
		}
	}
	d.lines = lines
	return d, ""
}

// askClean lists what no container uses. Every line is a question of its own.
func (m Model) askClean() Model {
	if m.disk == nil || m.sizing {
		m.note = "Docker is still measuring, try again in a moment"
		return m
	}
	var list []choice
	if im := m.disk.UnusedImages; len(im) > 0 {
		lines := []string{"Images that no container uses, not even a stopped one:"}
		for i, x := range im {
			if i == 15 {
				lines = append(lines, "  … and "+itoa(len(im)-i)+" more (docker image ls shows all)")
				break
			}
			lines = append(lines, "  "+x.Name+"  "+dock.Size(x.Size))
		}
		lines = append(lines, "", "Docker can pull them again as long as they are in a registry. An image that was only built here has to be built again, and its layers may stay in the build cache until you delete that too.")
		n := plural(len(im), "unused image", "unused images")
		list = append(list, choice{n + ", " + dock.Size(m.disk.UnusedSize), dialog{
			kind: dlgConfirm, title: "Delete " + n + "?", lines: lines, what: "deleted " + n, doing: "deleting " + n,
			change: manage.Change{Kind: manage.RemoveImages, Items: im}}})
	}
	if m.disk.Cache > 0 {
		list = append(list, choice{"build cache, " + dock.Size(m.disk.Cache), dialog{
			kind: dlgConfirm, title: "Delete the build cache?", what: "deleted the build cache", doing: "deleting the build cache",
			lines:  []string{"Deletes all build cache that no running build uses. The next docker build takes longer, nothing else changes."},
			change: manage.Change{Kind: manage.PruneCache}}})
	}
	for _, v := range m.disk.UnusedVolumes {
		name := v.Name
		if len(name) == 64 && strings.Trim(name, "0123456789abcdef") == "" {
			name = name[:12] // Docker made this name up; nobody types 64 characters
		}
		list = append(list, choice{"volume " + name + ", " + dock.Size(v.Size), dialog{
			kind: dlgConfirm, title: "Delete volume " + name + "?", want: name, what: "deleted volume " + name, doing: "deleting volume " + name,
			lines: []string{"Volume " + v.Name + "  " + dock.Size(v.Size), "",
				"Deletes the volume AND THE DATA IN IT. This cannot be undone.",
				"After docker compose down the volume of a database looks unused too. Look inside first if you are not sure."},
			change: manage.Change{Kind: manage.RemoveVolume, Items: []dock.Item{v}}}})
	}
	if len(list) == 0 {
		m.note = "nothing to clean up: no unused images or volumes, no build cache"
		return m
	}
	m.dlg = &dialog{kind: dlgPick, title: "Clean up: what no container uses", choices: list}
	return m
}

// dialogKey handles a key while a dialog is open.
func (m Model) dialogKey(k tea.KeyMsg) (Model, tea.Cmd) {
	d := *m.dlg
	key := k.String()
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	switch {
	case d.kind == dlgResult:
		if key == "enter" || key == "esc" || key == "q" {
			m.dlg = nil
		}
		return m, nil
	case key == "esc" || d.want == "" && (key == "q" || key == "n" && d.kind == dlgConfirm):
		m.dlg, m.note = nil, "nothing was changed"
		return m, nil
	case d.kind == dlgPick:
		switch key {
		case "up", "k":
			d.choice = max(d.choice-1, 0)
		case "down", "j":
			d.choice = min(d.choice+1, len(d.choices)-1)
		case "enter":
			d = d.choices[d.choice].next
		}
	case d.want == "":
		if key == "y" {
			return m.start(d)
		}
	case key == "enter":
		if d.typed == d.want {
			return m.start(d)
		}
	case key == "backspace":
		if r := []rune(d.typed); len(r) > 0 {
			d.typed = string(r[:len(r)-1])
		}
	case k.Type == tea.KeyRunes:
		if s := d.typed + printable(string(k.Runes)); len([]rune(s)) <= 256 {
			d.typed = s
		}
	}
	m.dlg = &d
	return m, nil
}

// start does what the user confirmed.
func (m Model) start(d dialog) (Model, tea.Cmd) {
	m.dlg, m.busy = nil, d.doing+" …"
	g := m.mgr
	return m, func() tea.Msg { return doneMsg{d.what, g.Apply(context.Background(), d.change)} }
}

// result shows what a change did.
func (m Model) result(msg doneMsg) Model {
	res := msg.result
	title, text := "Done: "+msg.what, "you "+msg.what
	switch {
	case !res.Done:
		title, text = "Not done: "+msg.what, "not done: "+msg.what
	case res.Warn:
		title = "Done, but look: " + msg.what
	}
	m.dlg = &dialog{kind: dlgResult, title: title, lines: res.Lines}
	m.events = record(m.events, event{at: time.Now(), warn: !res.Done || res.Warn, text: text})
	return m
}

// dialogStillValid closes a question about a container that is gone.
func (m *Model) dialogStillValid() {
	if m.dlg == nil || m.dlg.id == "" {
		return
	}
	for _, c := range m.reading.Containers {
		if c.ID == m.dlg.id {
			return
		}
	}
	m.dlg, m.note = nil, "the container is gone; nothing was changed"
}

func (m Model) dialogView(width, height int) string {
	d := m.dlg
	inner := max(width-4, 10)
	var lines []string
	for _, l := range d.lines {
		if strings.TrimSpace(l) == "" {
			lines = append(lines, "")
			continue
		}
		indent := strings.Repeat(" ", len(l)-len(strings.TrimLeft(l, " ")))
		for _, w := range wrapWords(printable(l), max(inner-len(indent), 10)) {
			lines = append(lines, " "+indent+w)
		}
	}
	switch d.kind {
	case dlgPick:
		room := max(height-4, 1) // the chosen line stays visible in a long list
		top := min(max(d.choice-room+1, 0), max(len(d.choices)-room, 0))
		for i := top; i < min(top+room, len(d.choices)); i++ {
			line := "   " + printable(d.choices[i].text)
			if i == d.choice {
				line = styleTitle.Render(" ▸ " + printable(d.choices[i].text))
			}
			lines = append(lines, line)
		}
		lines = append(lines, "", styleDim.Render(" ↑↓ choose · Enter next · Esc cancel"))
	case dlgConfirm:
		lines = append(lines, "")
		if d.want != "" {
			lines = append(lines, " Type "+styleBold.Render(printable(d.want))+" and press Enter (Esc cancels):",
				" > "+printable(d.typed)+"▏")
		} else {
			lines = append(lines, styleWarn.Render(" y yes · n no"))
		}
	case dlgResult:
		lines = append(lines, "", styleDim.Render(" Enter or Esc closes"))
	}
	if len(lines) > height-2 { // keep the question at the bottom visible
		lines = lines[len(lines)-(height-2):]
	}
	return panel(printable(d.title), lines, width, height, colBorder)
}
