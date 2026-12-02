package cmdadmin

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/cyril-fl/tide/v2/core/services/process/listactivity"
	"github.com/cyril-fl/tide/v2/core/services/style"
)

// periodNames say the periods of listactivity in the activity tab.
var periodNames = map[string]string{"1d": "last day", "7d": "last 7 days", "30d": "last 30 days", "90d": "last 3 months",
	"180d": "last 6 months", "all": "all time"}

// visibleActivity is the entries holding the filter in their account, action, title or client, whatever its case.
func (m *model) visibleActivity() []listactivity.Row {
	if m.activityFilter == "" {
		return m.activity
	}
	var rows []listactivity.Row
	for _, row := range m.activity {
		if strings.Contains(strings.ToLower(row.Account+" "+action(row)+" "+row.Title+" "+row.Source), strings.ToLower(m.activityFilter)) {
			rows = append(rows, row)
		}
	}
	return rows
}

func (m *model) activityKey(key string) tea.Cmd {
	switch key {
	case "up", "k", "down", "j", "pgup", "pgdown":
		m.step(&m.activityCursor, len(m.visibleActivity()), key)
	case "p":
		m.period, m.activityCursor = next(listactivity.Periods, m.period), 0
		return m.load()
	case "/":
		m.filtering = true
	case "esc":
		// The filter first, then the account the sheet chose.
		if m.activityFilter == "" && m.activityName != "" {
			m.activityName, m.activityCursor = "", 0
			return m.load()
		}
		m.activityFilter, m.activityCursor = "", 0
	}
	return nil
}

func (m *model) activityFilterKey(msg tea.KeyPressMsg) tea.Cmd {
	switch key := msg.String(); key {
	case "esc":
		m.filtering, m.activityFilter = false, ""
	case "enter":
		m.filtering = false
	case "backspace":
		if runes := []rune(m.activityFilter); len(runes) > 0 {
			m.activityFilter = string(runes[:len(runes)-1])
		}
	case "up", "down", "pgup", "pgdown":
		m.step(&m.activityCursor, len(m.visibleActivity()), key)
		return nil
	default:
		m.activityFilter += msg.Text
	}
	m.activityCursor = 0
	return nil
}

func (m *model) activityView() string {
	rows := m.visibleActivity()
	return m.scrolled(m.activityLine(), scroll{total: len(m.activity), shown: len(rows), cursor: m.activityCursor, flex: 3,
		empty: "Nothing in this period", none: "No entry matches"}, func(first, last int) [][]string { return m.activityTable(rows[first:last]) })
}

// activityTable is the entries under an upper-case header, the titles cut so that the line fits the terminal.
func (m *model) activityTable(rows []listactivity.Row) [][]string {
	cells := activityCells(rows, "01-02 15:04")
	for i, title := range cells[0] {
		cells[0][i] = strings.ToUpper(title)
	}
	m.fit(cells, 3)
	return cells
}

// activityLine is the filter on the left while there is one, and on the right the period, the account and the count.
func (m *model) activityLine() string {
	count := fmt.Sprintf("%s · %d entries", periodNames[m.period], len(m.activity))
	if len(m.activity) >= activityLimit {
		count = fmt.Sprintf("%s · newest %d", periodNames[m.period], activityLimit)
	}
	if m.activityName != "" {
		count = m.activityName + " · " + count
	}
	left := ""
	if m.activityFilter != "" || m.filtering {
		count = fmt.Sprintf("%d of %d", len(m.visibleActivity()), len(m.activity))
		text := m.activityFilter
		if m.filtering {
			text += "▏"
		}
		left = style.Accent().Render("Filter: ") + m.clip(text, m.width-len("Filter: ")-len(count)-1)
	}
	return left + strings.Repeat(" ", max(1, m.width-lipgloss.Width(left)-lipgloss.Width(count))) + style.Subtle().Render(m.clip(count, m.width-lipgloss.Width(left)-1))
}
