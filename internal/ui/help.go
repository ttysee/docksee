package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

type helpEntry struct{ key, text string }

type helpSection struct {
	title   string
	entries []helpEntry
	note    string
}

var helpSections = []helpSection{
	{title: "Keys", entries: []helpEntry{
		{"↑ ↓  j k", "select a container"},
		{"PgUp PgDn g G", "page up and down, first and last"},
		{"f", "show only the containers that need attention (f again shows all)"},
		{"/", "search by name, image, compose project, state or port (Esc clears it)"},
		{"s", "change the order: problems first, or by name"},
		{"r", "read everything again now, sizes too"},
		{"R", "with -m: restart the selected container (asks first)"},
		{"d", "with -m: stop it (type its name to confirm)"},
		{"e", "with -m: start it (asks first)"},
		{"c", "with -m: clean up: choose unused images, the build cache or an unused volume (asks first; a volume needs its name)"},
		{"? h", "this help"},
		{"q", "quit"},
	}},
	{title: "Read-only (the default)", note: "docksee sends only GET requests to the Docker socket. It does not start, stop or delete anything, and it does not use environment variables, where passwords often are. Access to the socket itself is as powerful as root, so give it only to programs you trust."},
	{title: "Manage (with -m)", note: "R, d, e and c exist only when docksee was started with -m. Nothing is forced: when Docker refuses, docksee shows what it said. After a start or restart docksee looks whether the container stays up. Deleted images can be pulled or built again; a deleted volume is gone with its data."},
	{title: "The dot in front of a container", entries: []helpEntry{
		{"● green", "running, nothing to say about it"},
		{"● yellow", "there is a note about it"},
		{"● red", "there is a warning about it"},
		{"○ grey", "not running, and it ended normally"},
	}},
	{title: "Ports", entries: []helpEntry{
		{"every address", "bound to 0.0.0.0 or ::. Docker sends this traffic past ufw, so a ufw rule does not close the port. Another firewall, at your provider for example, still may: docksee cannot see that"},
		{"this machine only", "bound to 127.0.0.1"},
		{"red", "a port that databases and similar services usually use. docksee goes by the number and does not check what really listens there"},
	}},
	{title: "Rights", entries: []helpEntry{
		{"privileged", "the container is hardly separated from this machine: who breaks into it can take over the machine"},
		{"docker.sock", "who can reach the Docker socket can start a privileged container, so this is as much as root. Mounting it read-only does not change that"},
		{"as root", "the first process starts as root. Many images do, and some switch to another user later: docksee does not see that. Only a note"},
	}},
	{title: "Disk", note: "Unused means that no container uses it, not even a stopped one. An unused volume can still hold the only copy of your data: look inside before you delete it. For unused images only the space they do not share with other images is counted. Docker has to measure every volume for this, so sizes are read at the start, every 10 minutes and when you press r."},
	{title: "Events", note: "What changed since docksee started: containers that stopped, started, were restarted, replaced or removed, health, and your own changes. Kept in memory only, shown only when there are some and the window is large enough. What happens and is over between two readings (5 seconds) is not seen."},
	{title: "Restart loop", note: "A container is called looping when Docker is restarting it now, or when it was restarted 3 times or more and has been up for less than 10 minutes."},
}

func helpLines(width int) []string {
	const keyW = 18
	var out []string
	for i, sec := range helpSections {
		if i > 0 {
			out = append(out, "")
		}
		out = append(out, " "+styleTitle.Render(sec.title))
		if sec.note != "" {
			for _, l := range wrapWords(sec.note, max(width-2, 10)) {
				out = append(out, "  "+l)
			}
		}
		for _, e := range sec.entries {
			for j, l := range wrapWords(e.text, max(width-keyW-3, 10)) {
				k := strings.Repeat(" ", keyW)
				if j == 0 {
					k = styleBold.Render(pad(e.key, keyW, false))
				}
				out = append(out, "  "+k+" "+styleDim.Render(l))
			}
		}
	}
	return out
}

func (m Model) helpView(width, height int) string {
	lines := helpLines(width - 4)
	top := min(m.helpTop, max(len(lines)-height+2, 0))
	return panel("Help · ↑↓ scroll · esc closes", lines[top:], width, height, colBorder)
}

func (m Model) helpKey(k tea.KeyMsg) (Model, tea.Cmd) {
	page := max(m.bodyHeight()-3, 1)
	switch k.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "?", "h", "q", "enter":
		m.helping = false
	case "up", "k":
		m.helpTop--
	case "down", "j":
		m.helpTop++
	case "pgup":
		m.helpTop -= page
	case "pgdown":
		m.helpTop += page
	}
	m.helpTop = min(max(m.helpTop, 0), max(len(helpLines(m.width-4))-m.bodyHeight()+2, 0))
	return m, nil
}
