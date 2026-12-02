package cmdadmin

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/cyril-fl/tide/core/domain"
	"github.com/cyril-fl/tide/core/services/process/listusers"
	"github.com/cyril-fl/tide/core/services/style"
)

// hint is one shortcut of the footer; without a key it is a plain note.
type hint struct{ key, label string }

func (m *model) View() tea.View {
	body := strings.TrimRight(m.head()+"\n"+m.body(), "\n")
	if line := m.line(); line != "" {
		body += "\n\n" + line
	}
	footer := m.footer()
	padding := max(0, m.height-lipgloss.Height(body)-lipgloss.Height(footer)-1)
	view := tea.NewView(body + strings.Repeat("\n", padding) + "\n\n" + footer)
	view.AltScreen = true
	return view
}

// head is the tabs, or the account of the sheet.
func (m *model) head() string {
	if m.tab == tabAccounts && m.view != viewList {
		return style.Title().Render(m.clip("Account "+m.sheet, m.width))
	}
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
	switch {
	case m.tab == tabSettings:
		return "\n" + m.settingsView()
	case m.tab != tabAccounts:
		return "\n" + m.statusView()
	case m.view == viewSheet:
		return m.sheetView()
	case m.view == viewPlans:
		return m.plansView()
	}
	return m.listView()
}

// clip cuts text at width columns with an ellipsis; no width, no cut.
func (m *model) clip(text string, width int) string {
	if width <= 0 {
		return text
	}
	return ansi.Truncate(text, width, "…")
}

// wrap breaks the lines of text at the width of the terminal: a line cut at the edge would lose its end.
func (m *model) wrap(text string) string {
	if m.width <= 0 {
		return text
	}
	return lipgloss.NewStyle().Width(m.width).Render(text)
}

// Status

type level int

const (
	levelOK level = iota
	levelOff
	levelBad
)

// health is one line of the Health block: a dot, the name of the part and how it is.
func health(at level, name, text string) string {
	dot, tone := style.Subtle().Render("○"), style.Muted()
	switch at {
	case levelOK:
		dot, tone = lipgloss.NewStyle().Foreground(style.ColorSuccess()).Render("●"), lipgloss.NewStyle()
	case levelBad:
		dot, tone = style.Error().Render("✕"), style.Error()
	}
	return dot + " " + fmt.Sprintf("%-8s", name) + "  " + tone.Render(text)
}

func (m *model) statusView() string {
	if !m.loaded && m.statusErr == nil {
		return style.Empty().Render("Loading…")
	}
	lines := []string{style.Title().Render("Health")}
	lines = append(lines, m.healthLines(time.Now())...)
	if m.statusErr != nil {
		return m.wrap(strings.Join(lines, "\n") + "\n\n" + style.Subtle().Render(m.statusErr.Error()))
	}
	return m.wrap(strings.Join(lines, "\n") + "\n\n" + style.Title().Render("Data") + "\n" + m.dataLines())
}

// healthLines says how serve, the base, Silo, the MCP and the web app are. Without a reading of the base, nothing is
// known of serve and what it serves.
func (m *model) healthLines(now time.Time) []string {
	status := m.status
	database := health(levelOK, "database", "healthy · "+latency(status.DatabaseLatency))
	silo := health(levelOK, "silo", "healthy · "+latency(status.SiloLatency))
	if !status.SiloOK {
		silo = health(levelBad, "silo", "unreachable")
	}
	if m.statusErr != nil {
		database = health(levelBad, "database", "unreachable")
		unknown := func(name string) string { return health(levelOff, name, "unknown") }
		return []string{unknown("serve"), database, silo, unknown("mcp"), unknown("web")}
	}
	return []string{m.serveLine(now), database, silo, m.mcpLine(), m.webLine()}
}

func (m *model) serveLine(now time.Time) string {
	server := m.status.Server
	switch {
	case server == nil:
		return health(levelBad, "serve", "never started")
	case m.status.Running:
		return health(levelOK, "serve", fmt.Sprintf("running · %s · up %s", server.Version, short(now.Sub(server.StartedAt))))
	case !server.StoppedAt.IsZero():
		return health(levelBad, "serve", "stopped "+short(now.Sub(server.StoppedAt))+" ago")
	}
	return health(levelBad, "serve", "stopped "+short(now.Sub(server.HeartbeatAt))+" ago")
}

// mcpLine compares the setting with what serve really does.
func (m *model) mcpLine() string {
	addr := ""
	if m.status.Server != nil && m.status.Running {
		addr = m.status.Server.MCPAddr
	}
	switch {
	case addr != "":
		return health(levelOK, "mcp", "serving on "+addr)
	case !m.settings.McpEnabled:
		return health(levelOff, "mcp", "off (setting)")
	case m.status.Running:
		return health(levelBad, "mcp", "enabled but not serving")
	}
	return health(levelOff, "mcp", "serve stopped")
}

func (m *model) webLine() string {
	switch server := m.status.Server; {
	case server == nil || !m.status.Running:
		return health(levelOff, "web", "serve stopped")
	case server.WebAddr != "":
		return health(levelOK, "web", "served by serve")
	}
	return health(levelOff, "web", "not served by serve")
}

// dataLines are the counts in two columns, the files on a line of their own.
func (m *model) dataLines() string {
	s := m.status
	pairs := [][4]string{
		{"accounts", thousands(s.Accounts), "sessions", thousands(s.Sessions)},
		{"notes", thousands(s.Notes), "api tokens", thousands(s.APITokens)},
		{"folders", thousands(s.Folders), "trash", thousands(s.Trash)},
	}
	var labels, values, labels2 int
	for _, pair := range pairs {
		labels, values, labels2 = max(labels, len(pair[0])), max(values, len(pair[1])), max(labels2, len(pair[2]))
	}
	var lines []string
	for _, pair := range pairs {
		lines = append(lines, style.Muted().Render(fmt.Sprintf("%-*s", labels+3, pair[0]))+fmt.Sprintf("%-*s", values+3, pair[1])+
			style.Muted().Render(fmt.Sprintf("%-*s", labels2+2, pair[2]))+pair[3])
	}
	files := style.Muted().Render(fmt.Sprintf("%-*s", labels+3, "files")) + thousands(s.Files) + " · " + size(s.FilesSize)
	return strings.Join(append(lines, files), "\n")
}

// latency is the time of a query or a ping in milliseconds.
func latency(d time.Duration) string {
	if d < time.Millisecond {
		return "<1 ms"
	}
	return fmt.Sprintf("%d ms", d.Milliseconds())
}

// short writes a duration in its two largest units: 40s, 12m, 3h12m, 2d5h.
func short(d time.Duration) string {
	d = d.Round(time.Second)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh%dm", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%dd%dh", int(d.Hours())/24, int(d.Hours())%24)
}

// thousands writes 51059 as "51 059".
func thousands(n int64) string {
	digits := strconv.FormatInt(n, 10)
	var out []byte
	for i := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 && digits[i-1] != '-' {
			out = append(out, ' ')
		}
		out = append(out, digits[i])
	}
	return string(out)
}

// Accounts

// room is how many accounts the list shows: what the height leaves after the lines around the table.
func (m *model) room() int {
	return max(1, m.height-9)
}

func (m *model) listView() string {
	rows := m.visible()
	out := m.filterLine() + "\n\n"
	switch {
	case len(m.users) == 0:
		return out + style.Empty().Render("No accounts")
	case len(rows) == 0:
		return out + style.Empty().Render("No account matches")
	}
	first, room := 0, len(rows)
	if m.height > 0 && m.room() < len(rows) {
		room = m.room()
		first = min(max(0, m.cursor-room/2), len(rows)-room)
	}
	return out + style.Table(m.accountCells(rows[first:first+room]), m.cursor-first+1, 0)
}

// accountCells are the rows of the table, the names cut so that the line fits the width of the terminal.
func (m *model) accountCells(rows []listusers.Row) [][]string {
	notes := len("Notes")
	for _, row := range rows {
		notes = max(notes, len(strconv.Itoa(row.Notes)))
	}
	cells := [][]string{{"Name", "Plan", "Status", fmt.Sprintf("%*s", notes, "Notes"), "Created", "Last act."}}
	for _, row := range rows {
		cells = append(cells, []string{row.Name, row.Plan, statusWord(row), fmt.Sprintf("%*d", notes, row.Notes), date(row.CreatedAt), date(row.LastActive)})
	}
	if m.width > 0 {
		others := 2 // the margin of the cursor
		for col := 1; col < len(cells[0]); col++ {
			wide := 0
			for _, cell := range cells {
				wide = max(wide, lipgloss.Width(cell[col]))
			}
			others += 2 + wide
		}
		for _, cell := range cells {
			cell[0] = ansi.Truncate(cell[0], max(4, m.width-others), "…")
		}
	}
	return cells
}

func statusWord(row listusers.Row) string {
	switch {
	case row.Disabled:
		return "disabled"
	case row.Admin:
		return "admin"
	}
	return "active"
}

func date(at time.Time) string {
	if at.IsZero() {
		return "-"
	}
	return at.Local().Format(time.DateOnly)
}

// filterLine is the filter on the left and how many accounts it keeps on the right.
func (m *model) filterLine() string {
	count := fmt.Sprintf("%d accounts", len(m.users))
	if len(m.users) == 1 {
		count = "1 account"
	}
	left := style.Muted().Render("/ filter")
	if m.filter != "" || m.filtering {
		count = fmt.Sprintf("%d of %d", len(m.visible()), len(m.users))
		text := m.filter
		if m.filtering {
			text += "_"
		}
		left = style.Accent().Render("/ filter: ") + m.clip(text, m.width-len("/ filter: ")-len(count)-1)
	}
	return left + strings.Repeat(" ", max(1, m.width-lipgloss.Width(left)-len(count))) + style.Subtle().Render(count)
}

func (m *model) sheetView() string {
	user, ok := m.sheetRow()
	if !ok {
		return style.Empty().Render("Account not found")
	}
	toggle := "Disable"
	if user.Disabled {
		toggle = "Enable"
	}
	detail := fmt.Sprintf("plan %s · created %s · %d sessions · %d tokens", user.Plan, date(user.CreatedAt), user.Sessions, user.Tokens)
	cells := [][]string{{"Plan", user.Plan + " ›"}, {"Reset password"}, {toggle}, {"Revoke sessions"}}
	return m.wrap(style.Subtle().Render(detail)) + "\n\n" + style.Table(cells, m.sheetCursor, 0)
}

func (m *model) plansView() string {
	user, _ := m.sheetRow()
	cells := make([][]string, len(domain.Plans))
	for i, plan := range domain.Plans {
		cells[i] = []string{plan}
		if plan == user.Plan {
			cells[i] = append(cells[i], "current")
		}
	}
	return style.Subtle().Render("Choose the plan") + "\n\n" + style.Table(cells, m.planCursor, 0)
}

// Settings

func (m *model) settingsView() string {
	last := ""
	if !m.cleanedAt.IsZero() {
		last = "last run " + short(time.Since(m.cleanedAt)) + " ago"
	}
	cells := [][]string{
		{"mcp_enabled", strconv.FormatBool(m.settings.McpEnabled)},
		{"add_user_mode", m.settings.AddUserMode},
		{"cli_token_lifetime", m.settings.CLITokenLifetime},
		{"Clean now", last},
		{"Rotate secret", "›"},
	}
	rows := strings.Split(strings.TrimRight(style.Table(cells, m.setting, 0), "\n"), "\n")
	section := func(name string) string { return "  " + style.Title().Render(name) }
	out := append([]string{section("Server")}, rows[:rowClean]...)
	return strings.Join(append(append(out, "", section("Maintenance")), rows[rowClean:]...), "\n")
}

// line is the question waiting for an answer, else the result of the last action.
func (m *model) line() string {
	switch {
	case m.confirm != nil:
		return m.wrap(style.Accent().Render(m.confirm.ask + " y/n"))
	case m.failed:
		return m.wrap(style.Error().Render(m.message))
	case m.message != "":
		return m.wrap(style.Muted().Render(m.message))
	}
	return ""
}

func (m *model) hints() []hint {
	switch {
	case m.confirm != nil:
		return []hint{{"y", "Yes"}, {"⎋", "Cancel"}}
	case m.tab == tabAccounts && m.filtering:
		return []hint{{"⏎", "Keep"}, {"⎋", "Clear"}}
	case m.tab == tabAccounts && m.view != viewList:
		return []hint{{"↑↓", "Move"}, {"⏎", "Choose"}, {"⎋", "Back"}}
	}
	tabs := []hint{{"←→", "Tab"}, {"q", "Quit"}}
	switch m.tab {
	case tabAccounts:
		return append([]hint{{"↑↓", "Move"}, {"⏎", "Open"}, {"/", "Filter"}, {"a", "Add"}}, tabs...)
	case tabSettings:
		return append([]hint{{"↑↓", "Move"}, {"⏎", "Change"}}, tabs...)
	}
	refreshed := "refreshed just now"
	if ago := time.Since(m.refreshedAt); ago >= time.Second {
		refreshed = "refreshed " + short(ago) + " ago"
	}
	return append([]hint{{"", refreshed}}, tabs...)
}

// footer renders the shortcuts like the other screens, on as many lines as the width needs.
func (m *model) footer() string {
	var lines []string
	var line string
	for _, h := range m.hints() {
		part := style.Key().Render(h.key) + " " + style.Muted().Render(h.label)
		if h.key == "" {
			part = style.Muted().Render(h.label)
		}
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
