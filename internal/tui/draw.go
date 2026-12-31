package tui

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// overlay draws popup centred over lines.
func overlay(lines, popup []string, width, height int) []string {
	w := lipgloss.Width(popup[0])
	x, y := max(0, (width-w)/2), max(0, (height-len(popup))/2)
	out := slices.Clone(lines)
	for i, p := range popup {
		if y+i >= len(out) {
			break
		}
		bg := out[y+i]
		out[y+i] = ansi.Truncate(bg, x, "") + p + ansi.TruncateLeft(bg, x+w, "")
	}
	return out
}

// box draws a box height lines tall: notes set into its top and bottom
// borders, and body padded to fill it.
func box(top, bottom edge, body []string, width, height int, border lipgloss.Style) []string {
	if height < 2 {
		return nil
	}
	side := border.Render("│")
	lines := []string{topBorder(top, width, border)}
	for i := range height - 2 {
		line := ""
		if i < len(body) {
			line = ansi.Truncate(body[i], width-2, "…")
		}
		lines = append(lines, side+padRight(line, width-2)+side)
	}
	return append(lines, bottomBorder(bottom, width, border))
}

// topBorder is a box's top edge with the title set into it on the left and
// an optional note on the right.
func topBorder(e edge, width int, border lipgloss.Style) string {
	return edgeLine(e, width, border, "╭", "╮")
}

// bottomBorder is a box's bottom edge with optional notes set into it.
func bottomBorder(e edge, width int, border lipgloss.Style) string {
	return edgeLine(e, width, border, "╰", "╯")
}

// edge is what is set into a border: text on the left and on the right.
type edge struct{ left, right string }

func edgeLine(e edge, width int, border lipgloss.Style, open, closing string) string {
	room := width - 4
	right := e.right
	if right != "" {
		right = ansi.Truncate(right, room, "…")
		room -= lipgloss.Width(right) + 3
	}
	left := e.left
	if left != "" {
		left = ansi.Truncate(left, max(0, room-2), "…")
	}
	var out strings.Builder
	used := 2
	out.WriteString(border.Render(open + "─"))
	if left != "" {
		out.WriteString(" " + left + " ")
		used += lipgloss.Width(left) + 2
	}
	tail := border.Render(closing)
	used++
	if right != "" {
		tail = " " + right + " " + border.Render("─"+closing)
		used += lipgloss.Width(right) + 3
	}
	out.WriteString(border.Render(strings.Repeat("─", max(0, width-used))))
	out.WriteString(tail)
	return out.String()
}

// spread puts left and right at the two ends of a line width wide.
func spread(left, right string, width int) string {
	room := width - lipgloss.Width(right)
	if right != "" {
		room--
	}
	left = ansi.Truncate(left, max(0, room), "…")
	return left + strings.Repeat(" ", max(0, width-lipgloss.Width(left)-lipgloss.Width(right))) + right
}

func padRight(s string, width int) string {
	return s + strings.Repeat(" ", max(0, width-lipgloss.Width(s)))
}

// fill pads lines to height lines of width columns.
func fill(lines []string, height, width int) []string {
	out := make([]string, height)
	for i := range out {
		if i < len(lines) {
			out[i] = padRight(lines[i], width)
		} else {
			out[i] = strings.Repeat(" ", width)
		}
	}
	return out
}

// wrap word-wraps text to width and styles each line.
func wrap(style lipgloss.Style, text string, width int) []string {
	var out []string
	for line := range strings.SplitSeq(lipgloss.Wrap(text, width, ""), "\n") {
		out = append(out, style.Render(line))
	}
	return out
}
