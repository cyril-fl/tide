package style

import (
	"os"
	"strings"

	"charm.land/lipgloss/v2"
	"golang.org/x/term"
)

// gap separates the table columns.
const gap = "  "

// Header renders the three lines above a list: bold title, muted path, subtle info.
func Header(title, path, info string) string {
	return Title().Render(title) + "\n" + Muted().Render(path) + "\n" + Subtle().Render(info) + "\n"
}

// Table aligns the cells in columns, the main one in the terminal color and the others muted, and fills the width of
// the terminal (the main column takes what is left; no stretch in a pipe). cursor marks that row with an accent ›;
// cursor < 0 marks none and drops the margin (for a pipe).
func Table(rows [][]string, cursor, main int) string {
	width, _, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil {
		width = 0
	}
	return table(rows, cursor, main, width)
}

// Compact is Table at the width of its content, for a table a caller frames or indents itself.
func Compact(rows [][]string, cursor, main int) string {
	return table(rows, cursor, main, 0)
}

func table(rows [][]string, cursor, main, width int) string {
	widths := columnWidths(rows)
	if main < len(widths) && width > 0 {
		used := len(gap) * (len(widths) - 1)
		for _, w := range widths {
			used += w
		}
		if cursor >= 0 {
			used += 2 // the margin
		}
		widths[main] += max(0, width-used)
	}
	var output strings.Builder
	for i, cells := range rows {
		output.WriteString(margin(i, cursor) + line(cells, widths, main, i == cursor, width > 0) + "\n")
	}
	return output.String()
}

// Helpers

func columnWidths(rows [][]string) []int {
	var widths []int
	for _, cells := range rows {
		for i, cell := range cells {
			if i == len(widths) {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], lipgloss.Width(cell))
		}
	}
	return widths
}

func margin(row, cursor int) string {
	switch {
	case cursor < 0:
		return ""
	case row == cursor:
		return Accent().Bold(true).Render("›") + " "
	default:
		return "  "
	}
}

// line pads each cell but the last before styling it: escape codes would count in the padding.
func line(cells []string, widths []int, main int, selected, fill bool) string {
	parts := make([]string, len(cells))
	for i, cell := range cells {
		if i < len(cells)-1 || fill && i == main {
			cell += strings.Repeat(" ", widths[i]-lipgloss.Width(cell))
		}
		parts[i] = cellStyle(i == main, selected).Render(cell)
	}
	return strings.Join(parts, gap)
}

func cellStyle(main, selected bool) lipgloss.Style {
	switch {
	case main && selected:
		return Title()
	case main:
		return lipgloss.NewStyle()
	default:
		return Muted()
	}
}
