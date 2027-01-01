package ui

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/ttysee/docksee/internal/dock"
)

func sample() (*dock.Reading, *dock.Disk) {
	now := time.Now()
	ok := dock.Container{ID: "1", Name: "web", Image: "nginx", State: "running", Policy: "always", Started: now.Add(-time.Hour), Log: dock.Log{Driver: "local", Size: -1},
		Ports: []dock.Port{{HostIP: "0.0.0.0", HostPort: 443, ContainerPort: 443, Proto: "tcp"}, {HostIP: "::", HostPort: 443, ContainerPort: 443, Proto: "tcp"}}}
	bad := ok
	bad.ID, bad.Name, bad.Ports = "2", "zz-worker\x1b[31m", nil
	bad.State, bad.Restarts = "restarting", 7
	return &dock.Reading{At: now, Containers: []dock.Container{ok, bad}}, &dock.Disk{Images: 2, ImagesSize: 1e9}
}

func screen(w, h int) Model {
	r, d := sample()
	var m tea.Model = New(nil, "29")
	for _, msg := range []tea.Msg{tea.WindowSizeMsg{Width: w, Height: h}, readMsg{r: r}, diskMsg{d: d}} {
		m, _ = m.Update(msg)
	}
	return m.(Model)
}

func press(m Model, keys ...string) (Model, tea.Cmd) {
	var cmd tea.Cmd
	for _, k := range keys {
		msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		switch k {
		case "esc":
			msg = tea.KeyMsg{Type: tea.KeyEsc}
		case "enter":
			msg = tea.KeyMsg{Type: tea.KeyEnter}
		case "down":
			msg = tea.KeyMsg{Type: tea.KeyDown}
		}
		var n tea.Model
		n, cmd = m.Update(msg)
		m = n.(Model)
	}
	return m, cmd
}

func TestProblemsFirstAndSelectionStays(t *testing.T) {
	m := screen(120, 40)
	if m.rows[0].c.ID != "2" {
		t.Fatal("the container with a warning is not on top")
	}
	m, _ = press(m, "s")
	if m.rows[0].c.ID != "1" || m.rows[m.cursor].c.ID != "2" {
		t.Fatal("sorting by name lost the order or the selection")
	}
	m, _ = press(m, "f")
	if len(m.rows) != 1 || m.rows[0].c.ID != "2" {
		t.Fatal("f does not filter")
	}
	m, _ = press(m, "esc", "/", "4", "4", "3", "enter")
	if len(m.rows) != 1 || m.rows[0].c.ID != "1" {
		t.Fatal("search by port does not work")
	}
}

func TestViewFitsAndIsSafe(t *testing.T) {
	for _, size := range [][2]int{{44, 16}, {60, 30}, {80, 24}, {120, 36}, {200, 60}, {30, 8}} {
		m := screen(size[0], size[1])
		help, _ := press(m, "?")
		for _, v := range []string{m.View(), help.View()} {
			if w, h := lipgloss.Width(v), lipgloss.Height(v); w > size[0] || h > size[1] {
				t.Errorf("%v: the view is %dx%d", size, w, h)
			}
			if strings.Contains(v, "worker\x1b[31m") {
				t.Errorf("%v: an escape sequence from a name reached the terminal", size)
			}
		}
	}
}

func TestPortIsListedOnce(t *testing.T) {
	m := screen(120, 40)
	if got := m.portLines(70); len(got) != 1 || !strings.Contains(got[0], "every address") {
		t.Fatalf("got %q", got)
	}
}

func TestErrorKeepsTheLastReading(t *testing.T) {
	m, _ := screen(120, 40).Update(readMsg{err: errors.New("nothing answers")})
	if v := m.View(); !strings.Contains(v, "nothing answers") || !strings.Contains(v, "web") {
		t.Fatal("the error or the last reading is missing")
	}
}

// The promise of docksee: whatever key is pressed, Docker sees only GET.
func TestEveryKeyOnlyReads(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "d.sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	seen := map[string]int{}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen[r.Method]++
		mu.Unlock()
		if strings.HasSuffix(r.URL.Path, "/containers/json") {
			w.Write([]byte("[]"))
			return
		}
		w.Write([]byte("{}"))
	})}
	go srv.Serve(l)
	defer srv.Close()
	c, err := dock.Connect(context.Background(), sock)
	if err != nil {
		t.Fatal(err)
	}
	var run func(tea.Cmd)
	run = func(cmd tea.Cmd) {
		if cmd == nil {
			return
		}
		if b, ok := cmd().(tea.BatchMsg); ok {
			for _, x := range b {
				run(x)
			}
		}
	}
	m := screen(120, 40)
	m.src = c
	for k := rune('!'); k <= '~'; k++ {
		_, cmd := press(m, string(k))
		run(cmd)
	}
	for _, k := range []tea.KeyType{tea.KeyEnter, tea.KeyDelete, tea.KeyBackspace, tea.KeyTab, tea.KeySpace, tea.KeyCtrlD, tea.KeyCtrlR} {
		_, cmd := m.Update(tea.KeyMsg{Type: k})
		run(cmd)
	}
	if len(seen) != 1 || seen["GET"] < 3 {
		t.Fatalf("requests: %v", seen)
	}
}

type fakeSource struct{ diskErr error }

func (fakeSource) Read(context.Context) (*dock.Reading, error) { r, _ := sample(); return r, nil }
func (f fakeSource) ReadDisk(context.Context) (*dock.Disk, error) {
	_, d := sample()
	return d, f.diskErr
}

func TestStatus(t *testing.T) {
	var out strings.Builder
	warns, err := Status(context.Background(), fakeSource{}, "29", false, &out)
	if err != nil || warns != 1 {
		t.Fatalf("warnings %d, error %v", warns, err)
	}
	if s := out.String(); !strings.Contains(s, "443 (every address)") || !strings.Contains(s, "! zz-worker") || strings.Contains(s, "\x1b") {
		t.Fatalf("got\n%s", s)
	}
	if _, err := Status(context.Background(), fakeSource{errors.New("no sizes")}, "29", false, &out); err == nil {
		t.Fatal("half a reading must be an error, not a good result")
	}
}

func TestStatusJSON(t *testing.T) {
	var out strings.Builder
	if _, err := Status(context.Background(), fakeSource{}, "29", true, &out); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Containers []struct {
			Name  string
			Ports []struct{ Reach string }
		}
		Disk      struct{ Unused_images []any }
		Attention []struct{ Level, Container string }
	}
	if err := json.Unmarshal([]byte(out.String()), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Containers) != 2 || got.Containers[0].Ports[0].Reach != "all" || got.Attention[0].Level != "warning" || got.Disk.Unused_images == nil {
		t.Fatalf("got %s", out.String())
	}
}

// Pressing r does not start a second series of measurements.
func TestOneSeriesOfMeasurements(t *testing.T) {
	m := screen(120, 40)
	m.src = fakeSource{}
	old := sizesMsg(m.sizes)
	m, _ = press(m, "r")
	n, _ := m.Update(diskMsg{d: m.disk})
	m = n.(Model)
	if n, cmd := m.Update(old); cmd != nil || n.(Model).sizing {
		t.Fatal("an old timer started a measurement")
	}
	if n, cmd := m.Update(sizesMsg(m.sizes)); cmd == nil || !n.(Model).sizing {
		t.Fatal("the newest timer must start one")
	}
}
