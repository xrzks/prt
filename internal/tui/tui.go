// Package tui shows the listeners live and kills the one under the cursor.
package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/xrzks/portowner/internal/ports"
	"github.com/xrzks/portowner/internal/table"
)

const (
	refresh = 2 * time.Second
	// forceAfter keeps a held or double-tapped x from force-killing a process
	// that is still shutting down.
	forceAfter = time.Second
	// chrome is the lines around the list: header, blank, two of details,
	// message and footer.
	chrome = 6
)

// Options configures Run.
type Options struct {
	// Scan is never called again before it returned.
	Scan func(ctx context.Context) ([]table.Row, error)
	Kill func(ctx context.Context, l ports.Listener, force bool) error
	Home string
	In   io.Reader
	Out  io.Writer
}

// Run shows the list until the user quits or ctx is done.
func Run(ctx context.Context, opts Options) error {
	p := tea.NewProgram(newModel(ctx, opts, time.Now), tea.WithContext(ctx), tea.WithInput(opts.In), tea.WithOutput(opts.Out))
	_, err := p.Run()
	if err != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, tea.ErrInterrupted) {
		return context.Canceled
	}
	return err
}

type (
	tickMsg struct{}
	scanMsg struct {
		rows []table.Row
		err  error
	}
	killMsg struct {
		listener ports.Listener
		force    bool
		err      error
	}
)

type model struct {
	ctx  context.Context
	opts Options
	now  func() time.Time

	width, height int
	rows          []table.Row
	loaded        bool
	scanning      bool
	scanErr       error
	message       string
	failed        bool // message is an error

	// cursor is the selected row's key. It is empty after that row went away,
	// so that x never hits whichever row took its place.
	cursor string
	index  int // where the cursor is or was
	top    int
	// asked has when each process was sent SIGTERM.
	asked map[string]time.Time
}

func newModel(ctx context.Context, opts Options, now func() time.Time) *model {
	return &model{ctx: ctx, opts: opts, now: now, asked: map[string]time.Time{}}
}

func (m *model) Init() tea.Cmd { return tea.Batch(m.scan(), tick()) }

func tick() tea.Cmd {
	return tea.Tick(refresh, func(time.Time) tea.Msg { return tickMsg{} })
}

func (m *model) scan() tea.Cmd {
	if m.scanning {
		return nil
	}
	m.scanning = true
	return func() tea.Msg {
		rows, err := m.opts.Scan(m.ctx)
		return scanMsg{rows, err}
	}
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tickMsg:
		return m, tea.Batch(m.scan(), tick())
	case scanMsg:
		m.scanning, m.scanErr = false, msg.err
		if msg.err == nil {
			m.setRows(msg.rows)
		}
	case killMsg:
		m.killed(msg)
		return m, m.scan()
	case tea.KeyPressMsg:
		return m, m.key(msg.String())
	}
	return m, nil
}

func (m *model) setRows(rows []table.Row) {
	first := !m.loaded
	m.rows, m.loaded = rows, true
	if first && len(rows) > 0 {
		m.cursor = rows[0].Key()
	}
	found := false
	for i, r := range rows {
		if r.Key() == m.cursor {
			m.index, found = i, true
		}
	}
	if !found {
		m.cursor = ""
	}
	m.index = max(0, min(m.index, len(rows)-1))
}

func (m *model) selected() (table.Row, bool) {
	if m.cursor == "" || m.index >= len(m.rows) {
		return table.Row{}, false
	}
	return m.rows[m.index], true
}

func (m *model) move(to int) {
	if len(m.rows) == 0 {
		return
	}
	m.index = max(0, min(to, len(m.rows)-1))
	m.cursor = m.rows[m.index].Key()
	m.message = ""
}

func (m *model) key(key string) tea.Cmd {
	step := 1
	if m.cursor == "" {
		step = 0 // the first press only brings the cursor back
	}
	switch key {
	case "q", "esc", "ctrl+c":
		return tea.Quit
	case "down", "j":
		m.move(m.index + step)
	case "up", "k":
		m.move(m.index - step)
	case "g", "home":
		m.move(0)
	case "G", "end":
		m.move(len(m.rows) - 1)
	case "x":
		return m.kill()
	}
	return nil
}

func (m *model) kill() tea.Cmd {
	row, ok := m.selected()
	if !ok {
		m.message, m.failed = "nothing selected; move with the arrow keys", false
		return nil
	}
	l := row.Listener
	asked, force := m.asked[l.ProcessKey()]
	if force && m.now().Sub(asked) < forceAfter {
		return nil
	}
	if !force {
		m.asked[l.ProcessKey()] = m.now()
	}
	return func() tea.Msg {
		return killMsg{l, force, m.opts.Kill(m.ctx, l, force)}
	}
}

func (m *model) killed(msg killMsg) {
	l := msg.listener
	m.failed = msg.err != nil
	switch {
	case msg.err != nil:
		if !msg.force {
			delete(m.asked, l.ProcessKey())
		}
		m.message = msg.err.Error()
	case msg.force:
		m.message = fmt.Sprintf("force-killed %s (%d)", l.Process, l.PID)
	default:
		m.message = fmt.Sprintf("asked %s (%d) to stop; if it stays, x again forces it", l.Process, l.PID)
	}
}

// The terminal's own colors, so that it fits any theme.
var (
	sHead   = lipgloss.NewStyle().Bold(true)
	sFaint  = lipgloss.NewStyle().Faint(true)
	sCursor = lipgloss.NewStyle().Reverse(true)
	sBad    = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
)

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
	height := max(1, m.height-chrome)
	m.top = max(0, min(m.top, m.index, len(m.rows)-height))
	m.top = max(m.top, m.index-height+1)

	formatted := table.Format(m.rows, m.opts.Home)
	lines := []string{sHead.Render(formatted[0])}
	for i := m.top; i < min(len(m.rows), m.top+height); i++ {
		line := ansi.Truncate(formatted[i+1], m.width, "…")
		if m.rows[i].Key() == m.cursor {
			line = sCursor.Render(line + strings.Repeat(" ", max(0, m.width-ansi.StringWidth(line))))
		}
		lines = append(lines, line)
	}
	if len(m.rows) == 0 {
		text := "scanning"
		if m.loaded {
			text = "nothing is listening"
		}
		lines = append(lines, sFaint.Render(text))
	}
	for len(lines) < height+1 {
		lines = append(lines, "")
	}
	lines = append(lines, "")
	if row, ok := m.selected(); ok {
		lines = append(lines,
			sFaint.Render(table.Clean(row.Command)),
			sFaint.Render(fmt.Sprintf("%s, started %s", row.User, row.Started.Format("2 Jan 15:04"))))
	} else {
		lines = append(lines, "", "")
	}
	switch {
	case m.scanErr != nil:
		lines = append(lines, sBad.Render(table.Clean(m.scanErr.Error())))
	case m.failed:
		lines = append(lines, sBad.Render(table.Clean(m.message)))
	default:
		lines = append(lines, table.Clean(m.message))
	}
	lines = append(lines, sFaint.Render("x kill  j/k move  q quit"))
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, m.width, "…")
	}
	return strings.Join(lines, "\n")
}
