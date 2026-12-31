// Package tui shows the listeners live, those started from a project first,
// and kills the selected one. It looks and handles like dash.
package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/xrzks/portowner/internal/ports"
	"github.com/xrzks/portowner/internal/table"
)

const (
	refresh = 2 * time.Second
	// forceAfter keeps a held or double-tapped x from force-killing a process
	// that is still shutting down.
	forceAfter = time.Second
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
	spinMsg struct{}
	scanMsg struct {
		rows []table.Row
		err  error
	}
	killMsg struct {
		listener ports.Listener
		force    bool
		err      error
	}
	flashDoneMsg struct{ id int }
)

type model struct {
	ctx  context.Context
	opts Options
	now  func() time.Time

	width, height int

	rows     []table.Row
	loaded   bool
	scanning bool
	scanErr  error
	spin     int

	query     string
	filtering bool
	// selected is the selected row's key. It is empty after that row went
	// away, so that x never hits whichever row took its place.
	selected string
	index    int // where the selection is or was
	top      int // the first table line on screen
	detail   bool
	scroll   int
	help     bool

	flash    string
	flashErr bool
	flashID  int

	// asked has when each process was sent SIGTERM.
	asked map[string]time.Time
}

func newModel(ctx context.Context, opts Options, now func() time.Time) *model {
	return &model{ctx: ctx, opts: opts, now: now, asked: map[string]time.Time{}}
}

func (m *model) Init() tea.Cmd { return tea.Batch(m.scan(), tick(), spinTick()) }

func tick() tea.Cmd {
	return tea.Tick(refresh, func(time.Time) tea.Msg { return tickMsg{} })
}

func spinTick() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(time.Time) tea.Msg { return spinMsg{} })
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

// showFlash shows a passing message in the footer.
func (m *model) showFlash(message string, isErr bool) tea.Cmd {
	m.flash, m.flashErr = message, isErr
	m.flashID++
	id := m.flashID
	return tea.Tick(4*time.Second, func(time.Time) tea.Msg { return flashDoneMsg{id} })
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tickMsg:
		return m, tea.Batch(m.scan(), tick())
	case spinMsg:
		if !m.loaded && m.scanErr == nil {
			m.spin++
			return m, spinTick()
		}
	case scanMsg:
		m.scanning, m.scanErr = false, msg.err
		if msg.err == nil {
			m.setRows(msg.rows)
		}
	case killMsg:
		return m, tea.Batch(m.killed(msg), m.scan())
	case flashDoneMsg:
		if msg.id == m.flashID {
			m.flash = ""
		}
	case tea.KeyPressMsg:
		switch {
		case m.help:
			return m, m.helpKey(msg)
		case m.filtering:
			return m, m.filterKey(msg)
		}
		return m, m.key(msg.String())
	}
	return m, nil
}

func (m *model) setRows(rows []table.Row) {
	first := !m.loaded
	m.rows, m.loaded = rows, true
	if first {
		m.move(0)
		return
	}
	m.follow()
}

// follow finds the selected row again after the rows changed. If it is gone,
// nothing is selected.
func (m *model) follow() {
	visible := m.visible()
	for i, r := range visible {
		if r.Key() == m.selected {
			m.index = i
			return
		}
	}
	m.selected, m.detail = "", false
	m.index = max(0, min(m.index, len(visible)-1))
}

func (m *model) current() (table.Row, bool) {
	visible := m.visible()
	if m.selected == "" || m.index >= len(visible) {
		return table.Row{}, false
	}
	return visible[m.index], true
}

// move selects the row delta away, or without a selection the one closest to
// where it was.
func (m *model) move(delta int) {
	if m.selected == "" && (delta == 1 || delta == -1) {
		delta = 0
	}
	visible := m.visible()
	if len(visible) == 0 {
		return
	}
	m.index = max(0, min(m.index+delta, len(visible)-1))
	if key := visible[m.index].Key(); key != m.selected {
		m.selected, m.scroll = key, 0
	}
}

// The sections, in the order drawn and numbered.
const (
	projects = iota
	other
	sections
)

// groups splits the rows matching the filter into the sections: those started
// from a known folder, and the rest.
func (m *model) groups() [sections][]table.Row {
	var out [sections][]table.Row
	for _, r := range m.rows {
		if matches(r, m.query) {
			out[sectionOf(r)] = append(out[sectionOf(r)], r)
		}
	}
	return out
}

func sectionOf(r table.Row) int {
	if r.Project != "" {
		return projects
	}
	return other
}

// visible is the rows matching the filter, in table order.
func (m *model) visible() []table.Row {
	groups := m.groups()
	return append(groups[projects], groups[other]...)
}

// matches reports whether a row matches the filter by port, process, command
// or project.
func matches(r table.Row, query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	for _, field := range []string{strconv.Itoa(r.Port), r.Process, r.Command, r.Project} {
		if strings.Contains(strings.ToLower(field), q) {
			return true
		}
	}
	return false
}

// jumpTo selects the first row of section i, if it has any.
func (m *model) jumpTo(i int) {
	groups := m.groups()
	if len(groups[i]) == 0 {
		return
	}
	at := 0
	if i == other {
		at = len(groups[projects])
	}
	m.index = at
	m.move(0)
}

// filterKey edits the filter; enter keeps it, esc drops it.
func (m *model) filterKey(msg tea.KeyPressMsg) tea.Cmd {
	query := m.query
	switch msg.String() {
	case "ctrl+c":
		return tea.Quit
	case "esc":
		m.query, m.filtering = "", false
	case "enter":
		m.filtering = false
	case "backspace":
		if r := []rune(m.query); len(r) > 0 {
			m.query = string(r[:len(r)-1])
		}
	case "ctrl+u":
		m.query = ""
	case "down", "ctrl+n":
		m.move(1)
	case "up", "ctrl+p":
		m.move(-1)
	default:
		m.query += msg.Text
	}
	if m.query != query {
		m.follow()
		if m.selected == "" {
			m.index = 0
			m.move(0)
		}
	}
	return nil
}

// helpKey closes the keys popup on ?, esc, q or enter.
func (m *model) helpKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "ctrl+c":
		return tea.Quit
	case "?", "esc", "q", "enter":
		m.help = false
	}
	return nil
}

func (m *model) key(key string) tea.Cmd {
	switch key {
	case "q", "ctrl+c":
		return tea.Quit
	case "?":
		m.help = true
	case "1", "2":
		m.jumpTo(int(key[0] - '1'))
	case "tab", "shift+tab":
		if r, ok := m.current(); ok {
			m.jumpTo(sections - 1 - sectionOf(r))
		}
	case "j", "down":
		m.move(1)
	case "k", "up":
		m.move(-1)
	case "g", "home":
		m.index = 0
		m.move(0)
	case "G", "end":
		m.index = len(m.rows)
		m.move(0)
	case "/":
		m.filtering, m.detail = true, false
	case "esc":
		if m.detail {
			m.detail = false
		} else {
			m.query = ""
			m.follow()
		}
	case "enter":
		if _, ok := m.current(); ok {
			m.detail = true
		}
	case "J", "ctrl+e":
		m.scroll++
	case "K", "ctrl+y":
		m.scroll--
	case "ctrl+d", "pgdown", "space":
		m.scroll += m.height / 2
	case "ctrl+u", "pgup":
		m.scroll -= m.height / 2
	case "x":
		return m.kill()
	}
	return nil
}

func (m *model) kill() tea.Cmd {
	row, ok := m.current()
	if !ok {
		return m.showFlash("nothing selected; j or k selects", false)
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

func (m *model) killed(msg killMsg) tea.Cmd {
	l := msg.listener
	switch {
	case msg.err != nil:
		if !msg.force {
			delete(m.asked, l.ProcessKey())
		}
		return m.showFlash(msg.err.Error(), true)
	case msg.force:
		return m.showFlash(fmt.Sprintf("force-killed %s (%d)", l.Process, l.PID), false)
	}
	return m.showFlash(fmt.Sprintf("asked %s (%d) to stop; if it stays, x again forces it", l.Process, l.PID), false)
}
