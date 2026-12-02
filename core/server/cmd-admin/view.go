package cmdadmin

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/cyril-fl/tide/core/services/style"
)

// hint is one shortcut of the footer.
type hint struct{ key, label string }

func (m *model) View() tea.View {
	body := strings.TrimRight(m.tabs()+"\n\n"+m.body(), "\n")
	if line := m.line(); line != "" {
		body += "\n\n" + line
	}
	footer := m.footer()
	padding := max(0, m.height-lipgloss.Height(body)-lipgloss.Height(footer)-1)
	view := tea.NewView(body + strings.Repeat("\n", padding) + "\n\n" + footer)
	view.AltScreen = true
	return view
}

func (m *model) tabs() string {
	names := make([]string, len(tabNames))
	for i, name := range tabNames {
		names[i] = style.Muted().Render(name)
		if tab(i) == m.tab {
			names[i] = style.Accent().Bold(true).Underline(true).Render(name)
		}
	}
	return style.Title().Render("Tide admin") + "  " + strings.Join(names, "  ")
}

func (m *model) body() string {
	switch m.tab {
	case tabAccounts:
		return m.accounts()
	case tabSettings:
		return m.settingsView()
	}
	return m.statusView()
}

func (m *model) statusView() string {
	switch {
	case m.statusErr != nil:
		return style.Error().Render("Base unreachable: " + m.statusErr.Error())
	case !m.loaded:
		return style.Empty().Render("Loading…")
	}
	var out strings.Builder
	printStatus(&out, m.status, time.Now())
	if m.width > 0 {
		return lipgloss.NewStyle().Width(m.width).Render(out.String()) // a line cut at the edge would lose its end
	}
	return out.String()
}

// accounts lists as many as the height holds, the one selected in view.
func (m *model) accounts() string {
	if len(m.users) == 0 {
		return style.Empty().Render("No accounts")
	}
	rows, first := m.users, 0
	if room := m.height - 9; m.height > 0 && room < len(rows) {
		room = max(1, room)
		first = min(max(0, m.cursor-room/2), len(rows)-room)
		rows = rows[first : first+room]
	}
	cells := [][]string{{"Name", "Status", "Notes", "Sessions", "Tokens"}}
	for _, row := range rows {
		cells = append(cells, []string{row.Name, status(row), strconv.Itoa(row.Notes), strconv.Itoa(row.Sessions), strconv.Itoa(row.Tokens)})
	}
	user := m.users[m.cursor]
	detail := fmt.Sprintf("%s plan · created %s · active %s", user.Plan, user.CreatedAt.Local().Format(time.DateOnly), lastActive(user.LastActive))
	return style.Table(cells, m.cursor-first+1, 0) + "\n" + style.Subtle().Render(detail)
}

func (m *model) settingsView() string {
	cells := [][]string{
		{"mcp_enabled", strconv.FormatBool(m.settings.McpEnabled)},
		{"add_user_mode", m.settings.AddUserMode},
		{"cli_token_lifetime", m.settings.CLITokenLifetime},
	}
	return style.Table(cells, m.setting, 0) + "\n" + style.Subtle().Render("A running server applies a change at once.")
}

// line is the question waiting for an answer, else the result of the last action.
func (m *model) line() string {
	switch {
	case m.confirm != nil:
		return style.Accent().Render(m.confirm.ask + " y/n")
	case m.failed:
		return style.Error().Render(m.message)
	case m.message != "":
		return style.Muted().Render(m.message)
	}
	return ""
}

func (m *model) hints() []hint {
	if m.confirm != nil {
		return []hint{{"y", "Yes"}, {"⎋", "Cancel"}}
	}
	var hints []hint
	switch m.tab {
	case tabAccounts:
		toggle := "Disable"
		if user, ok := m.selected(); ok && user.Disabled {
			toggle = "Enable"
		}
		hints = []hint{{"↑↓", "Move"}, {"a", "Add"}, {"r", "Reset"}, {"d", toggle}, {"s", "Revoke"}}
	case tabSettings:
		hints = []hint{{"↑↓", "Move"}, {"↳", "Change"}, {"c", "Clean now"}, {"r", "Rotate secret"}}
	}
	return append(hints, hint{"←→", "Tab"}, hint{"q", "Quit"})
}

// footer renders the shortcuts like the other screens, on as many lines as the width needs.
func (m *model) footer() string {
	var lines []string
	var line string
	for _, h := range m.hints() {
		part := style.Key().Render(h.key) + " " + style.Muted().Render(h.label)
		if line != "" && m.width > 0 && lipgloss.Width(line)+3+lipgloss.Width(part) > m.width {
			lines, line = append(lines, line), ""
		}
		if line != "" {
			line += style.Subtle().Render(" · ")
		}
		line += part
	}
	return strings.Join(append(lines, line), "\n")
}
