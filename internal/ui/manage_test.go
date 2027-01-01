package ui

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/ttysee/docksee/internal/dock"
	"github.com/ttysee/docksee/internal/manage"
)

type recorder struct {
	got    []manage.Change
	result manage.Result
}

func (r *recorder) Apply(_ context.Context, c manage.Change) manage.Result {
	r.got = append(r.got, c)
	return r.result
}

// managed is a screen with a running web, a stopped job and things to clean up.
func managed(t *testing.T) (Model, *recorder) {
	t.Helper()
	rec := &recorder{result: manage.Result{Done: true, Lines: []string{"It is running."}}}
	now := time.Now()
	r := &dock.Reading{At: now, Containers: []dock.Container{
		{ID: "j", Name: "job", State: "exited", Policy: "no"},
		{ID: "w", Name: "web", Image: "nginx", State: "running", Policy: "always", Started: now.Add(-time.Hour)},
	}}
	d := &dock.Disk{UnusedImages: []dock.Item{{Name: "old:1", Size: 5e6, ID: "sha256:1", Tags: []string{"old:1"}}}, UnusedSize: 5e6, Cache: 1e6,
		UnusedVolumes: []dock.Item{{Name: "db", Size: 9e6}, {Name: strings.Repeat("ab", 32), Size: 1}}}
	var m tea.Model = New(fakeSource{}, "29").WithManager(rec)
	for _, msg := range []tea.Msg{tea.WindowSizeMsg{Width: 120, Height: 40}, readMsg{r: r}, diskMsg{d: d}} {
		m, _ = m.Update(msg)
	}
	mm := m.(Model)
	mm.byName = true
	mm.rebuild()
	return mm, rec
}

func sel(m Model, name string) Model {
	for i, r := range m.rows {
		if r.c.Name == name {
			m.moveTo(i)
		}
	}
	return m
}

// finish runs the command of a confirmed change and shows its result.
func finish(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	if cmd == nil || m.busy == "" {
		t.Fatal("nothing was started")
	}
	if n, c := press(m, "q"); c != nil || n.busy == "" {
		t.Fatal("keys must wait while a change runs")
	}
	n, _ := m.Update(cmd())
	return n.(Model)
}

func TestReadOnlyHasNoManageKeys(t *testing.T) {
	m := screen(120, 40)
	for _, k := range []string{"R", "d", "e", "c"} {
		n, cmd := press(m, k)
		if n.dlg != nil || n.busy != "" || cmd != nil {
			t.Fatalf("%s does something in read-only mode", k)
		}
	}
	if v := m.View(); strings.Contains(v, "restart ") && strings.Contains(v, "clean up") || !strings.Contains(v, "read-only") {
		t.Fatal("read-only must say so and show no manage keys")
	}
}

func TestRestartAsksFirst(t *testing.T) {
	m, rec := managed(t)
	m = sel(m, "web")
	if !strings.Contains(m.View(), "docksee · manage") {
		t.Fatal("the title must say manage")
	}
	n, cmd := press(m, "R", "n")
	if n.dlg != nil || cmd != nil || len(rec.got) != 0 {
		t.Fatal("n must not restart")
	}
	n, cmd = press(m, "R", "y")
	n = finish(t, n, cmd)
	if len(rec.got) != 1 || rec.got[0].Kind != manage.Restart || rec.got[0].ID != "w" {
		t.Fatalf("got %+v", rec.got)
	}
	if !strings.Contains(n.View(), "It is running.") || texts(n.events) != "you restarted web" {
		t.Fatalf("result or event is missing: %q", texts(n.events))
	}
}

func TestStopNeedsTheTypedName(t *testing.T) {
	m, rec := managed(t)
	m, cmd := press(sel(m, "web"), "d", "y", "enter")
	if cmd != nil || m.dlg == nil {
		t.Fatal("y is not enough to stop a container")
	}
	m, _ = m.Update1(tea.KeyMsg{Type: tea.KeyBackspace})
	m, cmd = press(m, "w", "e", "b", "enter")
	finish(t, m, cmd)
	if len(rec.got) != 1 || rec.got[0].Kind != manage.Stop {
		t.Fatalf("got %+v", rec.got)
	}
}

// Update1 is Update with the concrete type.
func (m Model) Update1(msg tea.Msg) (Model, tea.Cmd) { n, c := m.Update(msg); return n.(Model), c }

func TestRefusedWithAReason(t *testing.T) {
	m, _ := managed(t)
	for _, tc := range []struct{ name, key, want string }{
		{"web", "e", "running already"}, {"job", "d", "not running"}, {"job", "R", "not running"},
	} {
		n, _ := press(sel(m, tc.name), tc.key)
		if n.dlg != nil || !strings.Contains(n.note, tc.want) {
			t.Errorf("%s on %s: note %q", tc.key, tc.name, n.note)
		}
	}
	for want, c := range map[string]dock.Container{
		"Swarm":  {State: "running", Swarm: true},
		"paused": {State: "paused"},
		"dead":   {State: "dead"},
	} {
		if _, no := m.containerQuestion("R", c); !strings.Contains(no, want) {
			t.Errorf("%s: %q", want, no)
		}
	}
}

func TestStopWarnsAboutRmAndSharedNetwork(t *testing.T) {
	m, _ := managed(t)
	m.reading.Containers = append(m.reading.Containers, dock.Container{ID: "s", Name: "sidecar", State: "running", Network: "container:w"})
	d, _ := m.containerQuestion("d", dock.Container{ID: "w", Name: "web", State: "running", AutoRemove: true})
	text := strings.Join(d.lines, "\n")
	if !strings.Contains(text, "DELETES it") || !strings.Contains(text, "sidecar") {
		t.Fatalf("got\n%s", text)
	}
}

func TestQuestionIsCancelledWhenTheContainerGoes(t *testing.T) {
	m, rec := managed(t)
	m, _ = press(sel(m, "web"), "R")
	m, _ = m.Update1(readMsg{r: &dock.Reading{At: time.Now()}})
	m, cmd := press(m, "y")
	if m.dlg != nil || cmd != nil || len(rec.got) != 0 {
		t.Fatal("the question must be gone")
	}
}

func TestCleanUp(t *testing.T) {
	m, rec := managed(t)
	m, _ = press(m, "c")
	if m.dlg == nil || len(m.dlg.choices) != 4 {
		t.Fatalf("dialog %+v", m.dlg)
	}
	n, cmd := press(m, "enter", "y")
	finish(t, n, cmd)
	n, cmd = press(m, "down", "enter", "y")
	finish(t, n, cmd)
	// a volume needs its name
	n, cmd = press(m, "down", "down", "enter", "y", "enter")
	if cmd != nil || !strings.Contains(n.View(), "THE DATA IN IT") {
		t.Fatal("y is not enough to delete a volume")
	}
	n, _ = n.Update1(tea.KeyMsg{Type: tea.KeyBackspace})
	n, cmd = press(n, "d", "b", "enter")
	finish(t, n, cmd)
	if len(rec.got) != 3 || rec.got[0].Kind != manage.RemoveImages || rec.got[1].Kind != manage.PruneCache || rec.got[2].Kind != manage.RemoveVolume || rec.got[2].Items[0].Name != "db" {
		t.Fatalf("got %+v", rec.got)
	}
	if want := m.dlg.choices[3].next.want; want != "abababababab" {
		t.Fatalf("a name made up by Docker is shortened, got %q", want)
	}
	m.dlg, m.sizing = nil, true
	if m, _ = press(m, "c"); m.dlg != nil {
		t.Fatal("no clean up with sizes that are being measured")
	}
}

func TestDialogsFit(t *testing.T) {
	m, _ := managed(t)
	for i := 0; i < 60; i++ {
		m.disk.UnusedVolumes = append(m.disk.UnusedVolumes, dock.Item{Name: "v" + itoa(i)})
	}
	for _, size := range [][2]int{{44, 16}, {80, 24}, {160, 50}} {
		n, _ := m.Update1(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		n, _ = press(n, "c")
		for i := 0; i < 40; i++ {
			n, _ = press(n, "down")
		}
		if !strings.Contains(n.View(), "▸ "+strings.Split(n.dlg.choices[40].text, ",")[0]) {
			t.Errorf("%v: the chosen line is not visible", size)
		}
		q, _ := press(n, "enter")
		for _, v := range []string{n.View(), q.View()} {
			if lipgloss.Width(v) > size[0] || lipgloss.Height(v) > size[1] {
				t.Errorf("%v: too big", size)
			}
		}
	}
}
