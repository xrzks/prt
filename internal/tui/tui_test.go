package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/xrzks/portowner/internal/ports"
	"github.com/xrzks/portowner/internal/table"
)

type call struct {
	pid   int
	force bool
}

func row(port, pid int) table.Row {
	return table.Row{Listener: ports.Listener{Port: port, PID: pid, Process: "node", Command: "node server.js", User: "me"}}
}

type harness struct {
	*model
	calls []call
	err   error
	clock time.Time
}

func loaded(rows ...table.Row) *harness {
	h := &harness{clock: time.Unix(1000, 0)}
	h.model = newModel(context.Background(), Options{
		Kill: func(_ context.Context, l ports.Listener, force bool) error {
			h.calls = append(h.calls, call{l.PID, force})
			return h.err
		},
	}, func() time.Time { return h.clock })
	h.Update(tea.WindowSizeMsg{Width: 100, Height: 12})
	h.Update(scanMsg{rows: rows})
	return h
}

// press sends a key and the kill it causes, if any.
func (h *harness) press(key rune) {
	_, cmd := h.Update(tea.KeyPressMsg{Code: key, Text: string(key)})
	if cmd != nil && key == 'x' {
		if msg, ok := cmd().(killMsg); ok {
			h.Update(msg)
		}
	}
}

func TestKillThenForce(t *testing.T) {
	h := loaded(row(3000, 1), row(4000, 2))
	h.press('j')
	h.press('x')
	h.press('x') // too soon
	if len(h.calls) != 1 || h.calls[0] != (call{2, false}) {
		t.Fatalf("want one SIGTERM to 2, got %v", h.calls)
	}
	h.clock = h.clock.Add(forceAfter)
	h.press('x')
	if len(h.calls) != 2 || h.calls[1] != (call{2, true}) {
		t.Fatalf("want a forced kill of 2, got %v", h.calls)
	}
}

func TestNeverKillsTheNextRow(t *testing.T) {
	h := loaded(row(3000, 1), row(4000, 2))
	h.press('x')
	h.clock = h.clock.Add(time.Minute)
	h.Update(scanMsg{rows: []table.Row{row(4000, 2)}})
	h.press('x')
	if len(h.calls) != 1 {
		t.Fatalf("x hit the row that moved up: %v", h.calls)
	}
	h.press('j')
	h.press('x')
	if len(h.calls) != 2 || h.calls[1] != (call{2, false}) {
		t.Fatalf("want SIGTERM to 2 after selecting it, got %v", h.calls)
	}
}

func TestCursorFollowsRow(t *testing.T) {
	h := loaded(row(4000, 2))
	h.Update(scanMsg{rows: []table.Row{row(3000, 1), row(4000, 2)}})
	h.press('x')
	if len(h.calls) != 1 || h.calls[0].pid != 2 {
		t.Fatalf("cursor left its row: %v", h.calls)
	}
}

func TestFailedKill(t *testing.T) {
	h := loaded(row(3000, 1))
	h.err = errors.New("belongs to root")
	h.press('x')
	if !strings.Contains(h.render(), "belongs to root") {
		t.Fatalf("error not shown:\n%s", h.render())
	}
	h.press('x')
	if len(h.calls) != 2 || h.calls[1].force {
		t.Fatalf("a failed SIGTERM must not lead to a forced kill: %v", h.calls)
	}
}

func TestRenderFits(t *testing.T) {
	var rows []table.Row
	for i := range 20 {
		rows = append(rows, row(3000+i, i+2))
	}
	h := loaded(rows...)
	h.press('G')
	out := ansi.Strip(h.render())
	if lines := strings.Split(out, "\n"); len(lines) != 12 {
		t.Errorf("got %d lines, want 12:\n%s", len(lines), out)
	}
	if !strings.Contains(out, "3019") || strings.Contains(out, "3000") {
		t.Errorf("list didn't scroll to the cursor:\n%s", out)
	}
	for _, size := range []tea.WindowSizeMsg{{Width: 1, Height: 1}, {Width: 10, Height: 3}} {
		h.Update(size)
		h.render()
	}
}

func TestSectionsAndFilter(t *testing.T) {
	system := row(22, 1)
	shop := row(3000, 2)
	shop.Project = "/Users/me/dev/shop"
	h := loaded(system, shop)
	h.opts.Home = "/Users/me"
	if r, _ := h.current(); r.Port != 3000 {
		t.Fatalf("projects come first, got %d", r.Port)
	}
	out := ansi.Strip(h.render())
	if strings.Index(out, "projects 1") > strings.Index(out, "other 1") || !strings.Contains(out, "~/dev/shop") {
		t.Errorf("wrong sections:\n%s", out)
	}
	h.press('2')
	if r, _ := h.current(); r.Port != 22 {
		t.Errorf("2 selects the first of the others, got %d", r.Port)
	}
	for _, key := range "/shop" {
		h.press(key)
	}
	if r, ok := h.current(); !ok || r.Port != 3000 || len(h.visible()) != 1 {
		t.Errorf("filter doesn't select its match: %v", h.visible())
	}
	if len(h.calls) != 0 {
		t.Errorf("typing a filter killed something: %v", h.calls)
	}
}

func TestDetailsCloseWhenGone(t *testing.T) {
	h := loaded(row(3000, 1), row(4000, 2))
	h.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if out := ansi.Strip(h.render()); !strings.Contains(out, "node server.js") {
		t.Fatalf("no details:\n%s", out)
	}
	h.press('?')
	if out := ansi.Strip(h.render()); !strings.Contains(out, "keys") {
		t.Fatalf("no keys popup:\n%s", out)
	}
	h.press('?')
	h.Update(scanMsg{rows: []table.Row{row(4000, 2)}})
	if _, ok := h.current(); ok || h.detail {
		t.Fatal("details moved on to another process")
	}
}
