package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/xrzks/portowner/internal/table"
)

var spinner = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// longIdle is when a project's process is worth a look.
const longIdle = time.Hour

func (m *model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.WindowTitle = "portowner"
	return v
}

func (m *model) render() string {
	if m.width == 0 {
		return ""
	}
	if m.width < 40 || m.height < 10 {
		return ansi.Truncate(sMuted.Render("portowner needs at least 40×10"), m.width, "")
	}
	footer := m.footer()
	room := m.height - 2 // top bar, and column labels or rule
	if footer != "" {
		room--
	}
	lines := []string{spread(" "+sBold.Render("portowner"), m.status()+" ", m.width)}
	if row, ok := m.current(); ok && m.detail {
		lines = append(lines, m.detailView(row, room)...)
	} else {
		cols := m.columns()
		label := ""
		if len(m.visible()) > 0 {
			label = cols.labels()
		}
		lines = append(lines, label)
		lines = append(lines, m.tableView(cols, room)...)
	}
	if footer != "" {
		lines = append(fill(lines, m.height-1, m.width), " "+footer)
	}
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, m.width, "")
	}
	lines = fill(lines, m.height, m.width)
	if m.help {
		lines = overlay(lines, m.keys(), m.width, m.height)
	}
	return strings.Join(lines, "\n")
}

// status is the top bar's right side: loading, or what went wrong.
func (m *model) status() string {
	switch {
	case m.scanErr != nil:
		msg := table.Clean(m.scanErr.Error())
		if m.loaded {
			msg += "; showing older data"
		}
		return sFail.Render("! " + msg)
	case !m.loaded:
		return sAccent.Render(spinner[m.spin%len(spinner)] + " loading")
	}
	return ""
}

// footer is the bottom line, shown only while there is a filter or a passing
// message.
func (m *model) footer() string {
	count := sMuted.Render(fmt.Sprintf("  %d of %d", len(m.visible()), len(m.rows)))
	switch {
	case m.filtering:
		return sAccent.Render("/ ") + sText.Render(m.query) + sAccent.Render("▏") + count
	case m.flash != "" && m.flashErr:
		return sFail.Render("! " + table.Clean(m.flash))
	case m.flash != "":
		return sText.Render(table.Clean(m.flash))
	case m.query != "":
		return sMuted.Render("/ ") + sSoft.Render(m.query) + count
	}
	return ""
}

// tableView is rows lines of the table, scrolled to keep the selection and
// the line above it in view.
func (m *model) tableView(cols columns, rows int) []string {
	var lines []string
	at, n := 0, 0
	for i, group := range m.groups() {
		if len(group) == 0 {
			continue
		}
		lines = append(lines, heading([]string{"projects", "other"}[i], len(group), m.width))
		for _, r := range group {
			if n == m.index {
				at = len(lines)
			}
			n++
			lines = append(lines, m.row(r, cols))
		}
	}
	if len(lines) == 0 && m.loaded {
		text := "nothing is listening"
		if m.query != "" {
			text = fmt.Sprintf("nothing matches %q; esc clears the filter", m.query)
		}
		lines = []string{"  " + sMuted.Render(text)}
	}
	if at-1 < m.top {
		m.top = at - 1
	}
	if at >= m.top+rows {
		m.top = at - rows + 1
	}
	m.top = max(0, min(m.top, len(lines)-rows))
	return lines[m.top:min(len(lines), m.top+rows)]
}

// heading opens a section: its title, how many rows it has, and a rule to the
// edge.
func heading(title string, count, width int) string {
	left := " " + sSoft.Bold(true).Render(title) + " " + sFaint.Render(strconv.Itoa(count)) + " "
	return left + sLine.Render(strings.Repeat("─", max(0, width-lipgloss.Width(left)-1)))
}

// columns is the width of each table column; 0 hides it.
type columns struct {
	port, process, project, idle, conns, address int
}

const (
	gap  = 2 // between columns
	lead = 2 // the selection bar and a space
)

func (c columns) used() int {
	n := lead - gap
	for _, w := range []int{c.port, c.process, c.project, c.idle, c.conns, c.address} {
		if w > 0 {
			n += w + gap
		}
	}
	return n
}

// columns sizes the columns to the visible rows, dropping the least useful
// ones when width runs out.
func (m *model) columns() columns {
	c := columns{port: len("port"), process: len("process"), idle: len("idle"), conns: len("conns"), address: len("address")}
	for _, r := range m.visible() {
		c.port = max(c.port, len(strconv.Itoa(r.Port)))
		c.process = max(c.process, lipgloss.Width(table.Clean(r.Process)))
		if r.Project != "" {
			c.project = max(c.project, lipgloss.Width(m.project(r)), len("project"))
		}
		text, _ := m.idle(r)
		c.idle = max(c.idle, lipgloss.Width(text))
		c.conns = max(c.conns, len(strconv.Itoa(r.Connections)))
		c.address = max(c.address, lipgloss.Width(addresses(r)))
	}
	c.process, c.project, c.address = min(c.process, 24), min(c.project, 44), min(c.address, 24)

	room := m.width - 1 // a margin on the right
	for _, drop := range []*int{&c.address, &c.conns} {
		if c.used() <= room {
			break
		}
		*drop = 0
	}
	if over := c.used() - room; over > 0 && c.project > 0 {
		c.project -= min(over, max(0, c.project-12))
	}
	if over := c.used() - room; over > 0 {
		c.process -= min(over, max(0, c.process-8))
	}
	return c
}

func (c columns) labels() string {
	line := strings.Repeat(" ", lead)
	for _, col := range []struct {
		name  string
		width int
	}{
		{"port", c.port},
		{"process", c.process},
		{"project", c.project},
		{"idle", c.idle},
		{"conns", c.conns},
		{"address", c.address},
	} {
		if col.width > 0 {
			line += padRight(col.name, col.width+gap)
		}
	}
	return sFaint.Render(line)
}

func (m *model) row(r table.Row, c columns) string {
	current := r.Key() == m.selected
	paint := func(s lipgloss.Style, text string) string {
		if current {
			s = s.Background(colSelect)
		}
		return s.Render(text)
	}
	// cell fits styled text to w columns, padding with the row's background.
	cell := func(text string, w int) string {
		if w == 0 {
			return ""
		}
		text = ansi.Truncate(text, w, "…")
		return text + paint(sText, strings.Repeat(" ", max(0, w-lipgloss.Width(text))+gap))
	}

	line, portStyle := "  ", sText
	if current {
		line, portStyle = paint(sAccent, "▌")+paint(sText, " "), sBold
	}
	line += cell(paint(portStyle, strconv.Itoa(r.Port)), c.port)
	line += cell(paint(sSoft, table.Clean(r.Process)), c.process)
	if c.project > 0 {
		// The end of a path says the most.
		project := m.project(r)
		if over := lipgloss.Width(project) - c.project; over > 0 {
			project = ansi.TruncateLeft(project, over+1, "…")
		}
		line += cell(paint(sText, project), c.project)
	}
	idle, idleStyle := m.idle(r)
	line += cell(paint(idleStyle, idle), c.idle)
	connStyle := sMuted
	if r.Connections > 0 {
		connStyle = sSoft
	}
	line += cell(paint(connStyle, strconv.Itoa(r.Connections)), c.conns)
	line += cell(paint(sMuted, addresses(r)), c.address)
	return line + paint(sText, strings.Repeat(" ", max(0, m.width-lipgloss.Width(line))))
}

func (m *model) project(r table.Row) string {
	if r.Project == "" {
		return ""
	}
	return table.Tilde(table.Clean(r.Project), m.opts.Home)
}

func addresses(r table.Row) string { return strings.Join(r.Addresses, ", ") }

// idle is the idle column, and its style.
func (m *model) idle(r table.Row) (string, lipgloss.Style) {
	text := r.Idle.String()
	_, asked := m.asked[r.ProcessKey()]
	switch {
	case asked:
		return "stopping", sWork
	case text == "now":
		return text, sOK
	case r.Project != "" && r.Idle.Min >= longIdle:
		return text, sWork
	}
	return text, sMuted
}

// detailView is a rule naming the port and process, then rows lines of what
// is known about it, scrolled by m.scroll.
func (m *model) detailView(r table.Row, rows int) []string {
	idle, idleStyle := m.idle(r)
	width := m.width - 4
	content := []string{""}
	add := func(label, value string, style lipgloss.Style) {
		const labelWidth = 13
		for i, line := range wrap(style, value, max(1, width-labelWidth)) {
			if i > 0 {
				label = ""
			}
			content = append(content, sMuted.Render(padRight(label, labelWidth))+line)
		}
	}
	project := m.project(r)
	if project == "" {
		project = "unknown"
	}
	add("project", project, sText)
	add("idle", idle, idleStyle)
	add("connections", strconv.Itoa(r.Connections), sText)
	add("address", addresses(r), sText)
	add("pid", strconv.Itoa(r.PID), sText)
	add("user", r.User, sText)
	add("started", r.Started.Format("2 Jan 2006 15:04"), sText)
	var others []string
	for _, o := range m.rows {
		if o.ProcessKey() == r.ProcessKey() && o.Port != r.Port {
			others = append(others, strconv.Itoa(o.Port))
		}
	}
	if len(others) > 0 {
		add("other ports", strings.Join(others, ", "), sText)
	}
	add("command", table.Clean(r.Command), sSoft)

	m.scroll = max(0, min(m.scroll, len(content)-rows))
	note := ""
	if len(content) > rows {
		note = sMuted.Render(fmt.Sprintf("%d%%", 100*(m.scroll+rows)/len(content)))
	}
	title := sMuted.Render(strconv.Itoa(r.Port)+" ") + sBold.Render(table.Clean(r.Process))
	lines := []string{edgeLine(edge{title, note}, m.width, sLine, "─", "─")}
	for _, line := range content[m.scroll:min(len(content), m.scroll+rows)] {
		lines = append(lines, "  "+line)
	}
	return lines
}

// keys is the popup listing the keys.
func (m *model) keys() []string {
	rows := [][2]string{
		{"x", "kill; again to force it"},
		{"j k", "move"},
		{"g G", "first / last"},
		{"tab", "next section"},
		{"1 2", "projects, other"},
		{"enter esc", "details on their own / back"},
		{"J K", "scroll the details"},
		{"ctrl+d ctrl+u", "scroll half a page"},
		{"/", "filter; esc clears it"},
		{"?", "close this"},
		{"q", "quit"},
	}
	keyWidth := 0
	for _, r := range rows {
		keyWidth = max(keyWidth, len(r[0]))
	}
	body := []string{""}
	for _, r := range rows {
		body = append(body, "  "+sAccent.Render(padRight(r[0], keyWidth+3))+sSoft.Render(r[1])+"  ")
	}
	body = append(body, "")
	width := 0
	for _, line := range body {
		width = max(width, lipgloss.Width(line))
	}
	width = min(width+2, m.width)
	return box(edge{left: sAccent.Bold(true).Render("keys")}, edge{}, body, width, len(body)+2, sAccent)
}
