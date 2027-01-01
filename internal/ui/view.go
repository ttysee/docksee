package ui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/ttysee/docksee/internal/dock"
)

const (
	minWidth  = 44
	minHeight = 16
	wideFrom  = 80
	summaryH  = 6
	minExtra  = 4
)

func (m Model) tooSmall() bool { return m.width < minWidth || m.height < minHeight }

// View implements tea.Model.
func (m Model) View() string {
	if !m.ready {
		return "loading…"
	}
	if m.tooSmall() {
		text := fmt.Sprintf("Make the window at least %dx%d. q quits.", minWidth, minHeight)
		return lipgloss.NewStyle().Width(max(m.width, 1)).Render(text)
	}
	body := ""
	if m.dlg != nil {
		body = m.dialogView(m.width, m.bodyHeight())
	} else if m.helping {
		body = m.helpView(m.width, m.bodyHeight())
	} else {
		body = m.panels()
	}
	parts := append(m.banners(), body, m.footer())
	return lipgloss.NewStyle().MaxWidth(m.width).MaxHeight(m.height).Render(strings.Join(parts, "\n"))
}

func (m Model) banners() []string {
	if m.err == nil {
		return nil
	}
	text := " ✕ " + printable(m.err.Error())
	if m.reading != nil {
		text += " · showing " + m.reading.At.Format("15:04:05")
	}
	return []string{styleErr.Render(truncate(text, m.width))}
}

func (m Model) bodyHeight() int { return max(m.height-len(m.banners())-1, 3) }

func hint(key, label string) string {
	return " " + styleTitle.Render(key) + " " + styleDim.Render(label) + " "
}

func (m Model) footer() string {
	switch {
	case m.busy != "":
		return styleWarn.Render(truncate(" "+printable(m.busy)+" (keys wait until it is done)", m.width))
	case m.dlg != nil:
		return ""
	case m.searching:
		return styleWarn.Render(truncate(" search: "+printable(m.filter)+"▏  (Enter keeps it, Esc clears it)", m.width))
	case m.helping:
		return hint("↑↓", "scroll") + hint("esc", "close help")
	case m.note != "":
		return styleAccent.Render(truncate(" "+printable(m.note), m.width))
	}
	tail := hint("?", "help") + hint("q", "quit")
	line := ""
	hints := []string{hint("↑↓", "select")}
	if m.mgr != nil {
		hints = append(hints, hint("R", "restart"), hint("d", "stop"), hint("e", "start"), hint("c", "clean up"))
	}
	hints = append(hints, hint("f", "attention"), hint("/", "search"), hint("s", "sort"), hint("r", "read again"))
	for _, h := range hints {
		if lipgloss.Width(line+h+tail) > m.width {
			break
		}
		line += h
	}
	return line + tail
}

// ---- layout ------------------------------------------------------------------

func (m Model) panels() string {
	h := m.bodyHeight()
	if m.width < wideFrom { // stacked: summary, list, details with the rest below
		w, list := m.width, m.visibleRows()+2
		lines := append(m.detailLines(w-2), "", " "+styleTitle.Render("Needs attention"))
		lines = append(lines, m.attentionLines(w-2)...)
		return strings.Join([]string{
			panel(m.title(), m.summaryLines(), w, summaryH, colBorder),
			m.listPanel(w, list),
			panel(m.detailsTitle(), lines, w, h-summaryH-list, colBorder),
		}, "\n")
	}
	left := min(max(m.width*2/5, 36), 48)
	col := panel(m.title(), m.summaryLines(), left, summaryH, colBorder) + "\n" + m.listPanel(left, m.visibleRows()+2)
	if e := m.eventsHeight(); e > 0 {
		col += "\n" + panel("Events · since docksee started", m.eventLines(left-2, e-2), left, e, colBorder)
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, col, m.rightColumn(m.width-left, h))
}

func (m Model) visibleRows() int {
	h := m.bodyHeight()
	if m.width < wideFrom {
		return max((h-summaryH)*2/5, 5) - 2
	}
	return h - summaryH - 2 - m.eventsHeight()
}

// eventsHeight is the height of the Events panel: the lines it needs, as far
// as the list of containers leaves room, and a few lines of a long list.
func (m Model) eventsHeight() int {
	room := m.bodyHeight() - summaryH
	if len(m.events) == 0 || m.width < wideFrom || room < 14 {
		return 0
	}
	spare := room - len(m.rows) - 2
	return min(min(len(m.events), 8)+2, max(spare, 5))
}

// rightColumn gives every panel the lines it needs. When they do not all fit,
// the longest panel gives up lines first, so that none of them disappears
// while another one has lines to spare.
func (m Model) rightColumn(width, height int) string {
	titles := []string{m.detailsTitle(), "Needs attention", "Ports · who can reach them", "Disk"}
	content := [][]string{m.detailLines(width - 2), m.attentionLines(width - 2), m.portLines(width - 2), m.diskLines()}
	for len(titles) > 1 && height < minExtra*len(titles) {
		titles, content = titles[:len(titles)-1], content[:len(content)-1]
	}
	heights := make([]int, len(content))
	sum := 0
	for i, c := range content {
		heights[i] = max(len(c), 1) + 2
		sum += heights[i]
	}
	for ; sum > height; sum-- {
		big := 0
		for i := range heights {
			if heights[i] >= heights[big] {
				big = i
			}
		}
		heights[big]--
	}
	heights[len(heights)-1] += height - sum
	var parts []string
	for i, c := range content {
		parts = append(parts, panel(titles[i], fit(c, heights[i]-2), width, heights[i], colBorder))
	}
	return strings.Join(parts, "\n")
}

// fit says how many lines are not shown instead of dropping them silently.
func fit(lines []string, n int) []string {
	if len(lines) <= n || n < 1 {
		return lines
	}
	return append(append([]string{}, lines[:n-1]...), styleDim.Render(fmt.Sprintf(" … and %d more", len(lines)-n+1)))
}

// ---- summary and list --------------------------------------------------------

func (m Model) title() string {
	if m.mgr != nil {
		return "docksee · manage"
	}
	return "docksee · read-only"
}

func (m Model) summaryLines() []string {
	if m.reading == nil {
		return []string{" " + styleDim.Render("reading…")}
	}
	running, warns, notes := 0, 0, 0
	for _, c := range m.reading.Containers {
		if c.Running() {
			running++
		}
	}
	for _, n := range m.notices {
		if n.Warn {
			warns++
		} else {
			notes++
		}
	}
	dot := styleDim.Render(" · ")
	state := styleGood.Render("✓ nothing needs attention")
	switch {
	case warns > 0:
		state = styleErr.Render("! " + plural(warns, "warning", "warnings"))
		if notes > 0 {
			state += dot + styleDim.Render(plural(notes, "note", "notes"))
		}
	case notes > 0:
		state = styleDim.Render("· " + plural(notes, "note", "notes"))
	}
	return []string{
		" " + styleBold.Render("Docker "+printable(m.version)),
		" " + plural(len(m.reading.Containers), "container", "containers") + dot + itoa(running) + " running",
		" " + state,
		" " + styleDim.Render("read "+m.reading.At.Format("15:04:05")+" · every "+itoa(int(refreshEvery/time.Second))+"s"),
	}
}

func (m Model) listPanel(width, height int) string {
	title := "Containers"
	if len(m.rows) > 0 {
		title = fmt.Sprintf("Containers %d/%d", m.cursor+1, len(m.rows))
	}
	if m.attention {
		title += " · needs attention"
	}
	if m.filter != "" {
		title += " · /" + printable(m.filter)
	}
	var lines []string
	if len(m.rows) == 0 {
		msg := "no containers"
		switch {
		case m.reading == nil:
			msg = "reading…"
		case m.filter != "":
			msg = "nothing matches /" + printable(m.filter)
		case m.attention:
			msg = "✓ no container needs attention"
		}
		lines = []string{" " + styleDim.Render(msg)}
	}
	for i := m.top; i < min(m.top+height-2, len(m.rows)); i++ {
		lines = append(lines, m.listLine(m.rows[i], width-2, i == m.cursor))
	}
	return panel(title, lines, width, height, colBorder)
}

func dot(h health) (string, lipgloss.Style) {
	switch h {
	case healthOK:
		return "●", styleGood
	case healthNote:
		return "●", styleWarn
	case healthBad:
		return "●", styleErr
	}
	return "○", styleDim
}

func (m Model) listLine(r row, inner int, selected bool) string {
	mark, st := dot(r.state)
	right := shortState(r.c, m.reading.At)
	w := max(inner-4-lipgloss.Width(right)-1, 4)
	name := pad(printable(r.c.Name), w, false)
	if selected {
		bg := lipgloss.NewStyle().Background(colSelBg)
		return st.Background(colSelBg).Render(" "+mark) + bg.Bold(true).Render(" "+name+" "+right+" ")
	}
	return " " + st.Render(mark) + " " + name + " " + styleDim.Render(right)
}

func shortState(c dock.Container, now time.Time) string {
	switch {
	case c.State == "running" && c.Health == "unhealthy":
		return "unhealthy"
	case c.State == "running":
		return "up " + age(now.Sub(c.Started))
	case c.State == "exited":
		return "exited " + itoa(c.ExitCode)
	}
	return printable(c.State)
}

// age is a duration in its largest unit.
func age(d time.Duration) string {
	switch {
	case d < time.Minute:
		return itoa(max(int(d/time.Second), 0)) + "s"
	case d < time.Hour:
		return itoa(int(d/time.Minute)) + "m"
	case d < 48*time.Hour:
		return itoa(int(d/time.Hour)) + "h"
	}
	return itoa(int(d/(24*time.Hour))) + "d"
}

// ---- right side --------------------------------------------------------------

func field(label, value string) string {
	return " " + styleDim.Render(pad(label, 9, false)) + " " + value
}

func (m Model) detailsTitle() string {
	if r, ok := m.selected(); ok {
		return printable(r.c.Name)
	}
	return "Details"
}

func (m Model) detailLines(width int) []string {
	r, ok := m.selected()
	if !ok {
		return nil
	}
	c, now, room := r.c, m.reading.At, max(width-12, 8)
	var out []string
	add := func(label, value string, st lipgloss.Style) {
		out = append(out, field(label, st.Render(truncate(printable(value), room))))
	}
	add("Image", c.Image, styleText)
	if c.Project != "" {
		add("Compose", c.Project, styleText)
	}
	state, st := c.State, styleText
	switch c.State {
	case "running":
		state = "running for " + age(now.Sub(c.Started))
		switch c.Health {
		case "healthy":
			state, st = state+" · healthy", styleGood
		case "unhealthy":
			state, st = state+" · unhealthy", styleErr
		case "":
			state += " · no health check"
		default:
			state += " · health: " + c.Health
		}
	case "restarting":
		state, st = fmt.Sprintf("restarting · last exit code %d", c.ExitCode), styleErr
	case "exited":
		state = fmt.Sprintf("exited with code %d, %s ago", c.ExitCode, age(now.Sub(c.Ended)))
		if r.state == healthBad {
			st = styleErr
		}
	}
	add("State", state, st)
	policy := "restart policy: " + c.Policy
	if c.Restarts > 0 {
		policy += " · restarted " + plural(c.Restarts, "time", "times")
	}
	add("Restarts", policy, styleText)
	log := c.Log.Driver
	switch {
	case c.Log.Unlimited():
		log += ", no size limit"
	case c.Log.MaxSize != "":
		log += ", at most " + c.Log.MaxSize + " per file"
	}
	if c.Log.Size >= 0 {
		log += " · now " + dock.Size(c.Log.Size)
	}
	add("Logs", log, styleText)
	var rights []string
	st = styleText
	if c.Privileged {
		rights, st = append(rights, "privileged"), styleErr
	}
	if c.Socket {
		rights, st = append(rights, "can reach docker.sock"), styleErr
	}
	if c.Root {
		rights = append(rights, "starts as root")
	}
	if len(rights) == 0 {
		rights = []string{"ordinary user"}
	}
	add("Rights", strings.Join(rights, " · "), st)
	label := "Ports"
	for _, p := range mergePorts(c) {
		add(label, portText(p.Port)+" · "+reachText(p.Port), styleText)
		label = ""
	}
	if c.Network == "host" {
		add(label, "the host's network: not visible from here", styleText)
	} else if len(c.Ports) == 0 {
		add(label, "none published", styleDim)
	}
	return out
}

func (m Model) attentionLines(width int) []string {
	if m.reading == nil {
		return nil
	}
	if len(m.notices) == 0 {
		return []string{" " + styleGood.Render("✓ nothing needs attention")}
	}
	var out []string
	for _, n := range m.notices {
		mark, st := "· ", styleDim
		if n.Warn {
			mark, st = "! ", styleErr
		}
		out = append(out, " "+st.Render(mark)+truncate(printable(n.String()), max(width-4, 4)))
	}
	return out
}

type namedPort struct {
	dock.Port
	name string
}

// mergePorts joins the two bindings Docker makes for 0.0.0.0 and ::.
func mergePorts(c dock.Container) []namedPort {
	var out []namedPort
	seen := map[string]bool{}
	for _, p := range c.Ports {
		key := portText(p) + reachText(p)
		if !seen[key] {
			seen[key] = true
			out = append(out, namedPort{p, c.Name})
		}
	}
	return out
}

func portText(p dock.Port) string {
	s := itoa(p.HostPort) + " → " + itoa(p.ContainerPort)
	if p.Proto != "tcp" {
		s += "/" + p.Proto
	}
	return s
}

func reachText(p dock.Port) string {
	switch p.Reach() {
	case dock.ReachAll:
		return "every address"
	case dock.ReachLocal:
		return "this machine only"
	}
	return p.HostIP
}

// portLines lists all published ports, those that most can reach on top.
func (m Model) portLines(width int) []string {
	if m.reading == nil {
		return nil
	}
	var ports []namedPort
	for _, c := range m.reading.Containers {
		ports = append(ports, mergePorts(c)...)
	}
	if len(ports) == 0 {
		return []string{" " + styleDim.Render("no published ports")}
	}
	rank := func(p namedPort) int {
		r := int(p.Reach()) * 2
		if p.Reach() != dock.ReachLocal && p.Private() != "" {
			r++
		}
		return r
	}
	sort.SliceStable(ports, func(i, j int) bool {
		if a, b := rank(ports[i]), rank(ports[j]); a != b {
			return a > b
		}
		return ports[i].HostPort < ports[j].HostPort
	})
	var out []string
	for _, p := range ports {
		st := styleWarn
		switch {
		case p.Reach() == dock.ReachLocal:
			st = styleGood
		case p.Private() != "":
			st = styleErr
		}
		const reachW, portW = 17, 13
		out = append(out, " "+st.Render(pad(printable(reachText(p.Port)), reachW, false))+" "+
			pad(portText(p.Port), portW, false)+" "+styleDim.Render(truncate(printable(p.name), max(width-reachW-portW-4, 4))))
	}
	return out
}

func (m Model) diskLines() []string {
	if m.disk == nil {
		if m.diskErr != nil {
			return []string{" " + styleErr.Render(printable(m.diskErr.Error()))}
		}
		return []string{" " + styleDim.Render("Docker is measuring…")}
	}
	d := m.disk
	line := func(label string, size int64, n int, unused []dock.Item, unusedSize int64) string {
		s := pad(dock.Size(size), 8, true) + styleDim.Render(" in "+itoa(n))
		if len(unused) > 0 {
			s += styleWarn.Render("  " + itoa(len(unused)) + " unused, " + dock.Size(unusedSize))
		}
		return field(label, s)
	}
	out := []string{
		line("Images", d.ImagesSize, d.Images, d.UnusedImages, d.UnusedSize),
		line("Volumes", d.VolumesSize, d.Volumes, d.UnusedVolumes, d.VolumesUnused),
		field("Cache", pad(dock.Size(d.Cache), 8, true)+styleDim.Render(" left by docker build")),
	}
	if d.Total > 0 {
		out = append(out, field("Free", pad(dock.Size(d.Free), 8, true)+styleDim.Render(" of "+dock.Size(d.Total))))
	}
	return out
}
