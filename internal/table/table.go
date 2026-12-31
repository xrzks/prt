// Package table lays out listeners as text or JSON.
package table

import (
	"encoding/json"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/x/ansi"

	"github.com/xrzks/portowner/internal/idle"
	"github.com/xrzks/portowner/internal/ports"
)

// maxProcess keeps a long name from pushing the other columns away.
const maxProcess = 24

// Row is a listener and how long it has been idle.
type Row struct {
	ports.Listener
	Idle idle.Idle
}

// Format returns a header line and one line per row, in aligned columns.
func Format(rows []Row, home string) []string {
	cells := [][]string{{"PORT", "PROCESS", "PID", "PROJECT", "IDLE", "CONNS", "ADDRESS"}}
	for _, r := range rows {
		cells = append(cells, []string{
			strconv.Itoa(r.Port), ansi.Truncate(Clean(r.Process), maxProcess, "…"), strconv.Itoa(r.PID), Tilde(Clean(r.Project), home),
			r.Idle.String(), strconv.Itoa(r.Connections), strings.Join(r.Addresses, ","),
		})
	}
	widths := make([]int, len(cells[0]))
	for _, row := range cells {
		for i, cell := range row {
			widths[i] = max(widths[i], ansi.StringWidth(cell))
		}
	}
	lines := make([]string, len(cells))
	for n, row := range cells {
		var b strings.Builder
		for i, cell := range row {
			b.WriteString(cell)
			if i < len(row)-1 {
				b.WriteString(strings.Repeat(" ", widths[i]-ansi.StringWidth(cell)+2))
			}
		}
		lines[n] = b.String()
	}
	return lines
}

// Tilde shortens a path below home to ~/, and an unknown one to "-".
func Tilde(path, home string) string {
	if path == "" {
		return "-"
	}
	if rest, ok := strings.CutPrefix(path, home+"/"); ok && home != "" {
		return "~/" + rest
	}
	return path
}

// Clean replaces control characters, which a process could use to garble the
// terminal.
func Clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return '?'
		}
		return r
	}, s)
}

type jsonRow struct {
	Port        int       `json:"port"`
	Addresses   []string  `json:"addresses"`
	PID         int       `json:"pid"`
	Process     string    `json:"process"`
	Command     string    `json:"command"`
	User        string    `json:"user"`
	Project     string    `json:"project"`
	Started     time.Time `json:"started"`
	Connections int       `json:"connections"`
	IdleMin     int64     `json:"idle_min_seconds"`
	IdleMax     int64     `json:"idle_max_seconds"`
}

// WriteJSON writes the rows as a JSON array.
func WriteJSON(w io.Writer, rows []Row) error {
	out := make([]jsonRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, jsonRow{
			r.Port, r.Addresses, r.PID, r.Process, r.Command, r.User, r.Project, r.Started, r.Connections,
			int64(r.Idle.Min / time.Second), int64(r.Idle.Max / time.Second),
		})
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
