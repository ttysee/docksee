// Package ui is the terminal screen of docksee. It only reads, unless it was
// given a Manager (docksee --manage); see manage.go.
package ui

import (
	"context"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ttysee/docksee/internal/dock"
)

const (
	refreshEvery = 5 * time.Second
	sizesEvery   = 10 * time.Minute // Docker measures every volume for this
)

// Source is where the screen gets its data; a *dock.Client is one.
type Source interface {
	Read(context.Context) (*dock.Reading, error)
	ReadDisk(context.Context) (*dock.Disk, error)
}

type health int

const (
	healthOff health = iota // not running, and nothing wrong with that
	healthOK
	healthNote
	healthBad
)

type row struct {
	c     dock.Container
	state health
}

// Model is the whole screen.
type Model struct {
	src     Source
	version string

	reading *dock.Reading
	err     error
	disk    *dock.Disk
	diskErr error
	sizing  bool // Docker is measuring now
	sizes   int  // counts the measurements, so that only the newest one plans the next
	notices []dock.Notice

	rows        []row
	cursor, top int

	filter    string
	searching bool
	attention bool
	byName    bool
	helping   bool
	helpTop   int
	note      string
	events    []event // what changed while docksee was watching, newest last

	mgr  Manager // nil: read-only, and the keys that change things do not exist
	dlg  *dialog // the open question or answer of --manage
	busy string  // what --manage is doing right now; keys wait until it is done

	width, height int
	ready         bool
}

type readMsg struct {
	r      *dock.Reading
	err    error
	byHand bool
}
type diskMsg struct {
	d   *dock.Disk
	err error
}
type tickMsg struct{}
type sizesMsg int

// New creates the screen. version is the version of the Docker Engine.
func New(src Source, version string) Model {
	return Model{src: src, version: version, sizing: true}
}

func (m Model) read(byHand bool) tea.Cmd {
	src := m.src
	return func() tea.Msg {
		r, err := src.Read(context.Background())
		return readMsg{r, err, byHand}
	}
}

func (m Model) readDisk() tea.Cmd {
	src := m.src
	return func() tea.Msg {
		d, err := src.ReadDisk(context.Background())
		return diskMsg{d, err}
	}
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd { return tea.Batch(m.read(false), m.readDisk()) }

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height, m.ready = msg.Width, msg.Height, true
		m.clamp()
	case tickMsg:
		return m, m.read(false)
	case sizesMsg:
		if m.sizing || int(msg) != m.sizes {
			return m, nil
		}
		m.sizing = true
		return m, m.readDisk()
	case readMsg:
		m.apply(msg)
		if msg.byHand {
			return m, nil // the regular readings go on by themselves
		}
		// The next reading is planned only now: a slow Docker is not hurried.
		return m, tea.Tick(refreshEvery, func(time.Time) tea.Msg { return tickMsg{} })
	case diskMsg:
		m.sizing = false
		m.sizes++
		n := m.sizes
		if m.diskErr = msg.err; msg.err == nil {
			m.disk = msg.d
		}
		m.rebuild()
		return m, tea.Tick(sizesEvery, func(time.Time) tea.Msg { return sizesMsg(n) })
	case doneMsg:
		m.busy = ""
		m = m.result(msg)
		return m.refresh()
	case tea.KeyMsg:
		if m.busy != "" {
			return m, nil // a change is running: it is not interrupted
		}
		switch {
		case m.ready && m.tooSmall():
			if k := msg.String(); k == "q" || k == "ctrl+c" {
				return m, tea.Quit
			}
			return m, nil
		case m.dlg != nil:
			return m.dialogKey(msg)
		case m.searching:
			return m.searchKey(msg)
		case m.helping:
			return m.helpKey(msg)
		}
		return m.listKey(msg)
	}
	return m, nil
}

func (m Model) listKey(k tea.KeyMsg) (Model, tea.Cmd) {
	m.note = ""
	switch k.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "?", "h":
		m.helping, m.helpTop = true, 0
	case "/":
		m.searching = true
	case "esc":
		m.filter, m.attention = "", false
		m.rebuild()
	case "f":
		m.attention = !m.attention
		m.note = "showing all containers"
		if m.attention {
			m.note = "showing only containers that need attention (f shows all again)"
		}
		m.rebuild()
	case "s":
		m.byName = !m.byName
		m.note = "sort: problems first"
		if m.byName {
			m.note = "sort: name"
		}
		m.rebuild()
	case "r":
		m.note = readingAgain
		return m.refresh()
	case "up", "k":
		m.moveTo(m.cursor - 1)
	case "down", "j":
		m.moveTo(m.cursor + 1)
	case "pgup":
		m.moveTo(m.cursor - m.visibleRows())
	case "pgdown":
		m.moveTo(m.cursor + m.visibleRows())
	case "home", "g":
		m.moveTo(0)
	case "end", "G":
		m.moveTo(len(m.rows) - 1)
	default:
		if m.mgr != nil {
			return m.manageKey(k.String()), nil
		}
	}
	return m, nil
}

const readingAgain = "reading again…"

// refresh reads everything now, without waiting for the next regular reading.
func (m Model) refresh() (Model, tea.Cmd) {
	if m.sizing {
		return m, m.read(true)
	}
	m.sizing = true
	return m, tea.Batch(m.read(true), m.readDisk())
}

// apply takes in a reading and notes what changed since the one before.
func (m *Model) apply(msg readMsg) {
	failed := m.err != nil
	m.err = msg.err
	if msg.err != nil {
		if !failed && m.reading != nil {
			m.events = record(m.events, event{at: time.Now(), warn: true, text: "Docker cannot be read"})
		}
	} else if m.reading == nil || !msg.r.At.Before(m.reading.At) { // not overtaken by a newer one
		if failed && m.reading != nil {
			m.events = record(m.events, event{at: msg.r.At, text: "Docker can be read again"})
		}
		m.events = record(m.events, changes(m.reading, msg.r)...)
		m.reading = msg.r
		m.dialogStillValid()
	}
	if msg.byHand && m.note == readingAgain {
		m.note = ""
		if msg.err == nil {
			m.note = "read " + msg.r.At.Format("15:04:05")
		}
	}
	m.rebuild()
}

func (m Model) searchKey(k tea.KeyMsg) (Model, tea.Cmd) {
	switch k.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.searching, m.filter = false, ""
	case "enter":
		m.searching = false
	case "backspace":
		if r := []rune(m.filter); len(r) > 0 {
			m.filter = string(r[:len(r)-1])
		}
	case "ctrl+u":
		m.filter = ""
	default:
		if k.Type == tea.KeyRunes || k.Type == tea.KeySpace {
			if s := m.filter + printable(string(k.Runes)); len([]rune(s)) <= 64 {
				m.filter = s
			}
		}
	}
	m.rebuild()
	return m, nil
}

// rebuild judges the latest reading and keeps the selection on its container.
func (m *Model) rebuild() {
	if m.reading == nil {
		return
	}
	keep := ""
	if c, ok := m.selected(); ok {
		keep = c.c.ID
	}
	m.notices = dock.Judge(m.reading, m.disk)
	worst := map[string]health{}
	for _, n := range m.notices {
		h := healthNote
		if n.Warn {
			h = healthBad
		}
		worst[n.Container] = max(worst[n.Container], h)
	}
	m.rows = nil
	q := strings.ToLower(strings.TrimSpace(m.filter))
	for _, c := range m.reading.Containers {
		st, flagged := worst[c.Name]
		if !flagged && c.Running() {
			st = healthOK
		}
		if m.attention && !flagged {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(c.Name+" "+c.Image+" "+c.Project+" "+c.State+" "+portNumbers(c)), q) {
			continue
		}
		m.rows = append(m.rows, row{c, st})
	}
	if !m.byName {
		sort.SliceStable(m.rows, func(i, j int) bool { return m.rows[i].state > m.rows[j].state })
	}
	m.cursor = min(m.cursor, max(len(m.rows)-1, 0))
	for i, r := range m.rows {
		if r.c.ID == keep {
			m.cursor = i
		}
	}
	m.clamp()
}

func portNumbers(c dock.Container) string {
	var out []string
	for _, p := range c.Ports {
		out = append(out, itoa(p.HostPort), itoa(p.ContainerPort))
	}
	return strings.Join(out, " ")
}

func (m Model) selected() (row, bool) {
	if m.cursor < len(m.rows) {
		return m.rows[m.cursor], true
	}
	return row{}, false
}

func (m *Model) moveTo(i int) { m.cursor = i; m.clamp() }

func (m *Model) clamp() {
	m.cursor = min(max(m.cursor, 0), max(len(m.rows)-1, 0))
	vis := max(m.visibleRows(), 1)
	if m.cursor < m.top {
		m.top = m.cursor
	}
	if m.cursor >= m.top+vis {
		m.top = m.cursor - vis + 1
	}
	m.top = min(max(m.top, 0), max(len(m.rows)-vis, 0))
}
