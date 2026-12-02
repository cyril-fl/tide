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
	"github.com/cyril-fl/tide/core/services/process/readserverstatus"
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
	if m.tab == tabStatus && m.serviceSheet {
		return style.Title().Render("Service " + serviceNames[m.service])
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
	case m.tab == tabStorage:
		return "\n" + m.storageView()
	case m.tab == tabStatus && m.serviceSheet:
		return m.serviceSheetView()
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

// dot is the mark of a level, with the tone of the text next to it.
func dot(at level) (string, lipgloss.Style) {
	switch at {
	case levelOK:
		return lipgloss.NewStyle().Foreground(style.ColorSuccess()).Render("●"), lipgloss.NewStyle()
	case levelBad:
		return style.Error().Render("✕"), style.Error()
	}
	return style.Subtle().Render("○"), style.Muted()
}

// serviceNames are the names of the rows, as servicesOf gives them.
var serviceNames = []string{"api", "mcp", "web", "postgres", "silo"}

func (m *model) statusView() string {
	if !m.loaded && m.statusErr == nil {
		return style.Empty().Render("Loading…")
	}
	services := servicesOf(m.status, m.settings, m.statusErr, time.Now())
	cells := [][]string{{"NAME", "STATE", "VERSION", "ADDRESS", "PING"}}
	for _, service := range services {
		cells = append(cells, []string{service.name, service.state, service.version, service.address, service.ping})
	}
	columns := lineUp(cells, m.width)
	lines := []string{"     " + style.Muted().Render(strings.Join(columns(cells[0]), "")), " " + style.Title().Render("Tide")}
	for i, service := range services {
		if i == tideServices {
			lines = append(lines, "", " "+style.Title().Render("Services"))
		}
		mark := " "
		if i == m.service {
			mark = style.Accent().Bold(true).Render("›")
		}
		sign, tone := dot(service.level)
		row := columns(cells[i+1])
		lines = append(lines, " "+mark+" "+sign+" "+row[0]+tone.Render(strings.Join(row[1:], "")))
	}
	if m.statusErr != nil {
		lines = append(lines, "", " "+style.Subtle().Render(m.statusErr.Error()))
	}
	return m.wrap(strings.Join(lines, "\n"))
}

// lineUp lines the cells up, the address cut so that a row fits width (0: no cut) after its 5 marks: each
// cell comes padded with the gap that follows it, the last one trimmed.
func lineUp(cells [][]string, width int) func([]string) []string {
	widths := make([]int, len(cells[0]))
	for _, row := range cells {
		for i, cell := range row {
			widths[i] = max(widths[i], lipgloss.Width(cell))
		}
	}
	if width > 0 {
		others := 5 + 2*(len(widths)-1)
		for i, wide := range widths {
			if i != 3 {
				others += wide
			}
		}
		widths[3] = max(4, min(widths[3], width-others))
	}
	return func(row []string) []string {
		parts := make([]string, len(row))
		for i, cell := range row {
			cell = ansi.Truncate(cell, widths[i], "…")
			parts[i] = cell + strings.Repeat(" ", widths[i]-lipgloss.Width(cell)+2)
		}
		parts[len(parts)-1] = strings.TrimRight(parts[len(parts)-1], " ")
		return parts
	}
}

// howLong is how long ago a thing began, as the screen says it.
func howLong(d time.Duration) string {
	if d < time.Second {
		return "just now"
	}
	return short(d) + " ago"
}

// serviceSheetView is what the screen knows of the service of the sheet, why it fails, serve's last errors for the
// api, the actions on it and, when the screen cannot help, the command to run on the host.
func (m *model) serviceSheetView() string {
	now := time.Now()
	service := servicesOf(m.status, m.settings, m.statusErr, now)[m.service]
	state := service.state
	if since, ok := m.failing[service.name]; ok {
		state += " · " + howLong(now.Sub(since))
	}
	rows := append([][]string{{"  state", state}}, m.serviceDetails(now)...)
	for i := 1; i < len(rows); i++ {
		rows[i][0] = "  " + rows[i][0]
	}
	out := strings.TrimRight(style.Table(rows, -1, 1), "\n") + "\n"
	if text := why(service.state); (service.level != levelOK || service.state == "no folder") && text != "" {
		out += "\n  " + style.Error().Render(text) + "\n"
	}
	if command := m.restartCommand(); command != "" {
		out += "  On the host: " + style.Accent().Render(command) + "\n"
	}
	if m.service == svcAPI {
		out += m.errorLines(now)
	}
	actions := make([][]string, 0, 3)
	for _, action := range m.serviceActions() {
		actions = append(actions, []string{action})
	}
	return m.wrap(out + "\n" + style.Table(actions, m.sheetCursor, 0))
}

// errorLines are serve's last failures, the newest first, each on one line.
func (m *model) errorLines(now time.Time) string {
	if m.status.Server == nil || len(m.status.Server.Errors) == 0 {
		return "\n  " + style.Subtle().Render("No error since serve started") + "\n"
	}
	errs := m.status.Server.Errors
	out := "\n  " + style.Title().Render("Last errors") + "\n"
	for i := len(errs) - 1; i >= max(0, len(errs)-5); i-- {
		at := errs[i].At.Local().Format("15:04")
		if now.Sub(errs[i].At) >= 24*time.Hour {
			at = errs[i].At.Local().Format("01-02")
		}
		out += "  " + style.Muted().Render(at) + "  " + m.clip(errs[i].Text, m.width-9) + "\n"
	}
	return out
}

// restartCommand is what the host runs when the service of the sheet is down and the screen cannot help: postgres
// and silo are other containers, and a stopped serve hears no order. Else empty.
func (m *model) restartCommand() string {
	service := servicesOf(m.status, m.settings, m.statusErr, time.Now())[m.service]
	name := hostService(m.service)
	serveDown := m.statusErr == nil && !m.status.Running
	if service.level != levelBad || name == "" || (m.service == svcAPI || m.service == svcWeb) && !serveDown {
		return ""
	}
	return "make restart S=" + name
}

// serviceDetails are the rows of the sheet of a service under its state: a name and its value.
func (m *model) serviceDetails(now time.Time) [][]string {
	status, server := m.status, m.status.Server
	onOff := map[bool]string{true: "on", false: "off"}
	switch m.service {
	case svcAPI:
		if server == nil {
			return nil
		}
		started := server.StartedAt.Local().Format("2006-01-02 15:04")
		if status.Running {
			started += " (up " + short(now.Sub(server.StartedAt)) + ")"
		}
		return [][]string{{"version", server.Version}, {"started", started}, {"address", orNone(server.APIAddr)},
			{"listens", orNone(server.APIListen)}, {"heartbeat", howLong(now.Sub(server.HeartbeatAt))}}
	case svcMCP:
		addr := "none"
		if server != nil && status.Running {
			addr = orNone(server.MCPAddr)
		}
		return [][]string{{"address", addr}, {"setting", onOff[m.settings.McpEnabled]}}
	case svcWeb:
		folder := "none"
		if server != nil {
			folder = orNone(server.WebAddr)
		}
		return [][]string{{"folder", folder}, {"setting", onOff[m.settings.WebEnabled]}}
	case svcPostgres:
		if m.statusErr != nil {
			return [][]string{{"address", postgresAddr()}, {"error", m.statusErr.Error()}}
		}
		postgres := status.Postgres
		return [][]string{{"version", postgres.Version}, {"address", postgresAddr()}, {"database", size(postgres.Size)},
			{"connections", thousands(postgres.Connections)}, {"latency", latency(postgres.Latency)}}
	}
	rows := [][]string{{"endpoint", orNone(status.Silo.Endpoint)}, {"bucket", orNone(status.Silo.Bucket)},
		{"files", thousands(status.Usage.Files) + " · " + size(status.Usage.FilesSize)}}
	if !status.Silo.OK {
		return append(rows, []string{"error", status.Silo.Error})
	}
	return append(rows, []string{"latency", latency(status.Silo.Latency)})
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

// filterLine is the filter on the left and, on the right, the figures of the accounts or how many the filter keeps.
func (m *model) filterLine() string {
	var disabled, online, active int64
	now := time.Now()
	for _, row := range m.users {
		switch since := now.Sub(row.LastActive); {
		case row.Disabled:
			disabled++
		case since < readserverstatus.OnlineWindow:
			online, active = online+1, active+1
		case since < readserverstatus.ActiveWindow:
			active++
		}
	}
	count := accountsLine(int64(len(m.users)), disabled, online, active)
	left := style.Muted().Render("/ filter")
	if m.filter != "" || m.filtering {
		count = fmt.Sprintf("%d of %d", len(m.visible()), len(m.users))
		text := m.filter
		if m.filtering {
			text += "_"
		}
		left = style.Accent().Render("/ filter: ") + m.clip(text, m.width-len("/ filter: ")-len(count)-1)
	}
	return left + strings.Repeat(" ", max(1, m.width-lipgloss.Width(left)-lipgloss.Width(count))) + style.Subtle().Render(m.clip(count, m.width-lipgloss.Width(left)-1))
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
	cells := [][]string{
		{"mcp_enabled", strconv.FormatBool(m.settings.McpEnabled)},
		{"web_enabled", strconv.FormatBool(m.settings.WebEnabled)},
		{"add_user_mode", m.settings.AddUserMode},
		{"cli_token_lifetime", m.settings.CLITokenLifetime},
		{"Rotate secret", "›"},
	}
	rows := strings.Split(strings.TrimRight(style.Table(cells, m.setting, 0), "\n"), "\n")
	section := func(name string) string { return "  " + style.Title().Render(name) }
	out := append([]string{section("Server")}, rows[:rowRotate]...)
	return strings.Join(append(append(out, "", section("Maintenance")), rows[rowRotate:]...), "\n")
}

// Storage

// storageView is what the accounts hold, then the clean up and when it last ran (serve's hourly one or this screen's).
func (m *model) storageView() string {
	if !m.loaded {
		if m.statusErr != nil {
			return style.Error().Render(m.statusErr.Error())
		}
		return style.Empty().Render("Loading…")
	}
	rows := storageRows(m.status)
	values := 0
	for _, row := range rows {
		values = max(values, lipgloss.Width(row.value))
	}
	lines := make([]string, 0, len(rows)+2)
	for _, row := range rows {
		line := "   " + style.Muted().Render(fmt.Sprintf("%-10s", row.name)) + " " + row.value
		if row.note != "" {
			line += strings.Repeat(" ", values-lipgloss.Width(row.value)+4) + style.Subtle().Render(row.note)
		}
		lines = append(lines, line)
	}
	last := "never run"
	if server := m.status.Server; server != nil && !server.CleanedAt.IsZero() {
		last = "last run " + howLong(time.Since(server.CleanedAt))
	}
	clean := " " + style.Accent().Bold(true).Render("›") + " Clean now"
	lines = append(lines, "", clean+strings.Repeat(" ", max(2, 14+values-lipgloss.Width(clean)))+style.Subtle().Render(last))
	return m.wrap(strings.Join(lines, "\n"))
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
	case m.tab == tabAccounts && m.view != viewList, m.tab == tabStatus && m.serviceSheet:
		return []hint{{"↑↓", "Move"}, {"⏎", "Choose"}, {"⎋", "Back"}}
	}
	tabs := []hint{{"←→", "Tab"}, {"q", "Quit"}}
	switch m.tab {
	case tabStatus:
		return append([]hint{{"", "checked " + howLong(time.Since(m.refreshedAt))}, {"↑↓", "Move"}, {"⏎", "Open"}, {"r", "Recheck"}}, tabs...)
	case tabStorage:
		return append([]hint{{"⏎", "Clean now"}, {"r", "Recheck"}}, tabs...)
	}
	if m.tab == tabAccounts {
		return append([]hint{{"↑↓", "Move"}, {"⏎", "Open"}, {"/", "Filter"}, {"a", "Add"}}, tabs...)
	}
	return append([]hint{{"↑↓", "Move"}, {"⏎", "Change"}}, tabs...)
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
