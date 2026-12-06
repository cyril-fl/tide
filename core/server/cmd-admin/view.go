package cmdadmin

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/process/listusers"
	"github.com/cyril-fl/tide/v2/core/services/process/readserverstatus"
	"github.com/cyril-fl/tide/v2/core/services/style"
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

// selected is the look of the chosen row, and of the tab shown in bold: dark text on the accent.
var selected = lipgloss.NewStyle().Background(style.ColorAccent()).Foreground(lipgloss.Color("#1C1C1E"))

// head is the tabs, or the account of the sheet, with the spinner on the right while something runs.
func (m *model) head() string {
	title := style.Title().Render("Tide admin") + " "
	switch {
	case m.tab == tabAccounts && m.view != viewList:
		title = style.Title().Render(m.clip("Account "+m.sheet, m.width-2))
	case m.tab == tabStatus && m.serviceSheet:
		title = style.Title().Render("Service " + serviceNames[m.service])
	default:
		tabs := ""
		for i, name := range tabNames {
			tone := style.Muted()
			if tab(i) == m.tab {
				tone = selected.Bold(true)
			}
			tabs += " " + tone.Padding(0, 1).Render(name)
		}
		// A narrow terminal keeps the tabs, the name of the screen goes; the spinner needs 2 columns more.
		if m.width > 0 && lipgloss.Width(title+tabs)+2 > m.width {
			title = ""
		}
		title += tabs
	}
	if m.working() {
		title += strings.Repeat(" ", max(1, m.width-lipgloss.Width(title)-1)) + m.spin.View()
	}
	return title
}

func (m *model) body() string {
	switch {
	case m.tab == tabSettings:
		return "\n" + m.settingsView()
	case m.tab == tabStorage:
		return "\n" + m.storageView()
	case m.tab == tabActivity:
		return m.activityView()
	case m.tab == tabStatus && m.serviceSheet:
		return m.serviceSheetView()
	case m.tab != tabAccounts:
		return "\n" + m.statusView()
	case m.view == viewSheet:
		return m.sheetView()
	case m.view == viewPlans:
		return m.plansView()
	case m.view == viewSessions:
		return m.sessionsView()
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

// table renders rows under a muted header, in columns behind a margin, the column flex widened to the width of the
// terminal; cursor marks one of rows, or none when it is negative.
func (m *model) table(header []string, cells [][]string, cursor, flex int) string {
	if cursor >= 0 {
		cursor++
	}
	lines := m.aligned(append([][]string{header}, cells...), cursor, flex)
	lines[0] = style.Muted().Render(ansi.Strip(lines[0]))
	return strings.Join(lines, "\n")
}

// aligned lines the cells up in columns behind a margin, the column flex taking what the width of the terminal leaves,
// the row at cursor (if any) on the accent.
func (m *model) aligned(cells [][]string, cursor, flex int) []string {
	render := func() []string {
		return strings.Split(strings.TrimRight(style.Compact(cells, len(cells), 0), "\n"), "\n")
	}
	lines := render()
	if extra := m.width - widest(lines); m.width > 0 && extra > 0 {
		// The first row widened, the whole column follows; a copy, the caller keeps its cells.
		first := slices.Clone(cells[0])
		first[flex] += strings.Repeat(" ", extra)
		cells = append([][]string{first}, cells[1:]...)
		lines = render()
	}
	if cursor >= 0 && cursor < len(lines) {
		lines[cursor] = highlight(ansi.Strip(lines[cursor])[2:], widest(lines)-2)
	}
	return lines
}

// highlight puts text on the accent, as wide as width, one column into the margin.
func highlight(text string, width int) string {
	return " " + selected.Render(" "+text+strings.Repeat(" ", max(0, width-lipgloss.Width(text))))
}

func widest(lines []string) int {
	wide := 0
	for _, line := range lines {
		wide = max(wide, lipgloss.Width(line))
	}
	return wide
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
		return ""
	}
	services := servicesOf(m.status, m.settings, m.statusErr, time.Now())
	cells := [][]string{{"NAME", "STATE", "VERSION", "ADDRESS", "PING"}}
	for _, service := range services {
		cells = append(cells, []string{service.name, service.state, service.version, service.address, service.ping})
	}
	columns := lineUp(cells, m.width)
	wide := 0
	for _, row := range cells {
		wide = max(wide, lipgloss.Width(strings.Join(columns(row), "")))
	}
	lines := []string{"     " + style.Muted().Render(strings.Join(columns(cells[0]), "")), " " + style.Title().Render("Tide")}
	for i, service := range services {
		if i == tideServices {
			lines = append(lines, "", " "+style.Title().Render("Services"))
		}
		sign, tone := dot(service.level)
		row := columns(cells[i+1])
		line := "   " + sign + " " + row[0] + tone.Render(strings.Join(row[1:], ""))
		if i == m.service {
			line = highlight(" "+ansi.Strip(sign)+" "+strings.Join(row, ""), wide+3)
		}
		lines = append(lines, line)
	}
	if m.statusErr != nil {
		lines = append(lines, "", " "+style.Subtle().Render(m.statusErr.Error()))
	}
	return m.wrap(strings.Join(lines, "\n"))
}

// lineUp lines the cells up, the address widened or cut so that a row fills width (0: as it is) after its 5 marks: each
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
		widths[3] = max(4, width-others)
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
	rows := append([][]string{{"state", state}}, m.serviceDetails(now)...)
	out := m.table([]string{"FIELD", "VALUE"}, rows, -1, 1) + "\n"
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
	return m.wrap(out + "\n" + strings.Join(m.aligned(actions, m.sheetCursor, 0), "\n"))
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
	return m.scrolled(m.filterLine(), scroll{total: len(m.users), shown: len(rows), cursor: m.cursor,
		empty: "No accounts", none: "No account matches"}, func(first, last int) [][]string { return m.accountCells(rows[first:last]) })
}

// scroll is a list of rows: how many there are, how many the filter shows, the cursor among those, the column that
// takes the width left, and what is said with none at all or none shown.
type scroll struct {
	total, shown, cursor, flex int
	empty, none                string
}

// scrolled is line, then the table of the rows of list the height leaves room for, cellsOf giving their cells.
func (m *model) scrolled(line string, list scroll, cellsOf func(first, last int) [][]string) string {
	out := line + "\n\n"
	switch {
	case list.total == 0:
		return out + style.Empty().Render(list.empty)
	case list.shown == 0:
		return out + style.Empty().Render(list.none)
	}
	first, room := m.window(list.shown, list.cursor)
	cells := cellsOf(first, first+room)
	return out + m.table(cells[0], cells[1:], list.cursor-first, list.flex)
}

// window is the first of n rows shown and how many, the cursor kept in the middle when they do not all fit.
func (m *model) window(n, cursor int) (int, int) {
	if m.height <= 0 || m.room() >= n {
		return 0, n
	}
	room := m.room()
	return min(max(0, cursor-room/2), n-room), room
}

// fit cuts the column col of cells so that the line fits the width of the terminal, the cursor's margin counted.
func (m *model) fit(cells [][]string, col int) {
	if m.width <= 0 {
		return
	}
	others := 2
	for c := range cells[0] {
		if c == col {
			continue
		}
		wide := 0
		for _, cell := range cells {
			wide = max(wide, lipgloss.Width(cell[c]))
		}
		others += 2 + wide
	}
	for _, cell := range cells {
		cell[col] = ansi.Truncate(cell[col], max(4, m.width-others), "…")
	}
}

// accountCells are the rows of the table, the names cut so that the line fits the width of the terminal.
func (m *model) accountCells(rows []listusers.Row) [][]string {
	notes := len("Notes")
	for _, row := range rows {
		notes = max(notes, len(strconv.Itoa(row.Notes)))
	}
	header := make([]string, len(accountColumns))
	for i, column := range accountColumns {
		header[i] = strings.ToUpper(column)
	}
	header[3] = fmt.Sprintf("%*s", notes, header[3])
	cells := [][]string{header}
	for _, row := range rows {
		cells = append(cells, []string{row.Name, row.Plan, statusWord(row), fmt.Sprintf("%*d", notes, row.Notes), size(row.Storage()), date(row.CreatedAt), date(row.LastActive)})
	}
	m.fit(cells, 0)
	return cells
}

// accountColumns are the columns, in order, of the Accounts screen (upper-cased) and of user list, which adds sessions and tokens.
var accountColumns = []string{"Name", "Plan", "Status", "Notes", "Storage", "Created", "Active"}

func statusWord(row listusers.Row) string {
	switch {
	case row.Disabled && row.Admin:
		return "admin, disabled"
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

// filterLine is the filter on the left while there is one and, on the right, the figures of the accounts or how many the filter keeps.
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
	left := ""
	if m.filter != "" || m.filtering {
		count = fmt.Sprintf("%d of %d", len(m.visible()), len(m.users))
		text := m.filter
		if m.filtering {
			text += "▏"
		}
		left = style.Accent().Render("Filter: ") + m.clip(text, m.width-len("Filter: ")-len(count)-1)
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
	details := [][]string{
		{"plan", user.Plan}, {"status", statusWord(user)}, {"created", date(user.CreatedAt)}, {"last active", date(user.LastActive)},
		{"notes", thousands(int64(user.Notes))}, {"sessions", fmt.Sprintf("%d · %s", user.Sessions, plural(int64(user.Tokens), "token"))},
		{"notes size", size(user.NotesSize)}, {"files", plural(int64(user.Files), "file") + " · " + size(user.FilesSize)},
		{"trash", plural(int64(user.Trash), "item") + " · " + size(user.TrashSize)}, {"storage", size(user.Storage())},
	}
	cells := [][]string{{"Plan", user.Plan + " ›"}, {"Reset password"}, {toggle}, {"Revoke sessions"}, {"Sessions ›"}, {"Activity ›"}, {"Purge"}, {"Delete"}}
	actions := m.aligned(cells, m.sheetCursor, 1)
	if m.onlyAdmin(user) {
		cells[sheetDelete] = []string{"Delete", "last admin"}
		actions = m.aligned(cells, m.sheetCursor, 1)
		if m.sheetCursor != sheetDelete {
			actions[sheetDelete] = style.Muted().Render(ansi.Strip(actions[sheetDelete]))
		}
	}
	return m.wrap(m.table([]string{"FIELD", "VALUE"}, details, -1, 1)) + "\n" + strings.Join(actions, "\n")
}

func (m *model) plansView() string {
	user, _ := m.sheetRow()
	cells := make([][]string, len(domain.Plans))
	for i, plan := range domain.Plans {
		cells[i] = []string{plan, ""}
		if plan == user.Plan {
			cells[i][1] = "current"
		}
	}
	return m.table([]string{"PLAN", ""}, cells, m.planCursor, 1)
}

// Settings

func (m *model) settingsView() string {
	cells := [][]string{
		{"mcp_enabled", strconv.FormatBool(m.settings.McpEnabled), "MCP served on --mcp-addr"},
		{"web_enabled", strconv.FormatBool(m.settings.WebEnabled), "web app served on --web"},
		{"add_user_mode", m.settings.AddUserMode, "who can create an account"},
		{"cli_token_lifetime", m.settings.CLITokenLifetime, "life of a tide login"},
		{"inactive_accounts", m.settings.InactiveAccounts, "delete accounts unused this long"},
		{"Rotate secret", "›", ""},
	}
	rows := strings.Split(m.table([]string{"SETTING", "VALUE", "WHAT IT DOES"}, cells, m.setting, 2), "\n")
	section := func(name string) string { return "  " + style.Title().Render(name) }
	out := append([]string{rows[0], section("Server")}, rows[1:rowRotate+1]...)
	return m.wrap(strings.Join(append(append(out, "", section("Maintenance")), rows[rowRotate+1:]...), "\n"))
}

// Storage

// storageView is what the accounts hold, then the clean up and when it last ran (serve's hourly one or this screen's).
func (m *model) storageView() string {
	if !m.loaded {
		if m.statusErr != nil {
			return style.Error().Render(m.statusErr.Error())
		}
		return ""
	}
	cells := storageCells(m.status)
	lines := []string{m.table(cells[0], cells[1:], -1, 3)}
	last := "never run"
	if server := m.status.Server; server != nil && !server.CleanedAt.IsZero() {
		last = "last run " + howLong(time.Since(server.CleanedAt))
	}
	lines = append(lines, "", m.aligned([][]string{{"Clean now", last}}, 0, 1)[0])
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
	case (m.tab == tabAccounts || m.tab == tabActivity) && m.filtering:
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
	case tabActivity:
		hints := []hint{{"↑↓", "Move"}, {"p", "Period"}, {"/", "Filter"}}
		if m.activityName != "" && m.activityFilter == "" {
			hints = append(hints, hint{"⎋", "All accounts"})
		}
		return append(hints, tabs...)
	}
	if m.tab == tabAccounts {
		return append([]hint{{"↑↓", "Move"}, {"⏎", "Open"}, {"/", "Filter"}, {"s", "Sort: " + m.sort}, {"a", "Add"}}, tabs...)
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
