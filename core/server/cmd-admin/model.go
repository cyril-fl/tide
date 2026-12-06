package cmdadmin

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/process/disableuser"
	"github.com/cyril-fl/tide/v2/core/services/process/editserversettings"
	"github.com/cyril-fl/tide/v2/core/services/process/enableuser"
	"github.com/cyril-fl/tide/v2/core/services/process/listactivity"
	"github.com/cyril-fl/tide/v2/core/services/process/listsessions"
	"github.com/cyril-fl/tide/v2/core/services/process/listusers"
	"github.com/cyril-fl/tide/v2/core/services/process/readserversettings"
	"github.com/cyril-fl/tide/v2/core/services/process/readserverstatus"
	"github.com/cyril-fl/tide/v2/core/services/process/restartserver"
	"github.com/cyril-fl/tide/v2/core/services/process/revokesessions"
	"github.com/cyril-fl/tide/v2/core/services/silo"
	"github.com/cyril-fl/tide/v2/core/services/style"
	"github.com/uptrace/bun"
)

// refreshEvery is how often the tab shown reads the base again.
const refreshEvery = 5 * time.Second

// pageRows is how many rows pgup and pgdn move while the height of the terminal is unknown.
const pageRows = 10

// cleanedText is what the clean up says when it worked.
const cleanedText = "Cleaned up"

// lifetimes are the values of cli_token_lifetime, in the order the admin cycles through them.
var lifetimes = []string{"7d", "30d", "90d", "1y", "never"}

type tab int

const (
	tabStatus tab = iota
	tabAccounts
	tabStorage
	tabSettings
	tabActivity
)

var tabNames = []string{"Status", "Accounts", "Storage", "Settings", "Activity"}

// activityLimit is how many entries the activity tab reads, the newest: enough to scroll, light every refresh.
const activityLimit = 500

// accountView is what the accounts tab shows: the list, the sheet of one account, or the plans to choose from.
type accountView int

const (
	viewList accountView = iota
	viewSheet
	viewPlans
	viewSessions
)

// The rows of the settings tab, and of the sheet of an account.
const (
	rowMCP = iota
	rowWeb
	rowAddUserMode
	rowLifetime
	rowInactive
	rowRotate
	settingRows
)

const (
	sheetPlan = iota
	sheetReset
	sheetToggle
	sheetRevoke
	sheetSessions
	sheetActivity
	sheetPurge
	sheetDelete
	sheetRows
)

// formKind is what the admin does in a form, outside the screen: the program quits, the form runs, then it starts again.
type formKind int

const (
	formNone formKind = iota
	formAddUser
	formResetPassword
	formPurgeUser
	formDeleteUser
	formRotateSecret
)

type formAction struct {
	kind formKind
	name string // the account of the forms on one
}

// pending is an action waiting for a "y".
type pending struct {
	ask string
	act func() tea.Cmd
}

type tickMsg struct{}

// loadedMsg carries the base read for one tab.
type loadedMsg struct {
	tab      tab
	status   readserverstatus.Status
	users    []listusers.Row
	activity []listactivity.Row
	sessions []listsessions.Row // of the account of the sheet, when its sessions are shown
	settings domain.ServerSettings
	err      error
}

// doneMsg is the end of an action: text says what was done, err what went wrong.
type doneMsg struct {
	text string
	err  error
}

// process is what every plum process of the admin gives.
type process interface {
	Run()
	HasErr() bool
	GetErr() error
}

type model struct {
	ctx      context.Context
	db       bun.IDB
	connect  func(context.Context) (silo.Store, error)
	clean    func(context.Context) error
	interval time.Duration

	width, height int
	tab           tab

	status       readserverstatus.Status
	statusErr    error // the base cannot be read: status holds what could be
	loaded       bool  // status holds a full reading
	refreshedAt  time.Time
	service      int                  // the row of the status tab selected
	serviceSheet bool                 // the sheet of that service is open; sheetCursor is then on its actions
	failing      map[string]time.Time // since when this screen has seen each service fail

	users       []listusers.Row
	filter      string // the accounts shown are those whose name holds it
	sort        string // of sorts: the order of the accounts shown
	filtering   bool   // the keys type into the filter
	cursor      int    // in the accounts shown
	view        accountView
	sheet       string // the account of the sheet
	sheetCursor int
	planCursor  int

	sessions      []listsessions.Row // of the account of the sheet
	sessionCursor int

	settings domain.ServerSettings
	setting  int // the row selected

	activity       []listactivity.Row
	period         string // of listactivity.Periods
	activityName   string // the account whose journal is shown, all when empty
	activityFilter string // the entries shown are those holding it
	activityCursor int

	confirm  *pending
	busy     bool          // an action runs: only ctrl+c is heard, so none can start twice
	loads    int           // readings of the base under way
	spin     spinner.Model // turns in the head while busy or loading
	spinning bool          // a tick of spin is on its way
	focus    string        // the account the cursor goes to when the list is read
	message  string        // result of the last action
	failed   bool          // message is an error
	action   formAction
}

func newModel(ctx context.Context, db bun.IDB, connect func(context.Context) (silo.Store, error), clean func(context.Context) error) *model {
	spin := spinner.New(spinner.WithSpinner(spinner.Dot), spinner.WithStyle(style.Accent()))
	return &model{ctx: ctx, db: db, connect: connect, clean: clean, interval: refreshEvery, failing: map[string]time.Time{}, spin: spin, period: "7d", sort: sorts[0]}
}

func (m *model) Init() tea.Cmd {
	return tea.Batch(m.load(), m.tick())
}

// Update turns the spinner while something runs, around update.
func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if tick, ok := msg.(spinner.TickMsg); ok {
		if m.spinning = m.working(); !m.spinning {
			return m, nil
		}
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(tick)
		return m, cmd
	}
	cmd := m.update(msg)
	if m.working() && !m.spinning {
		m.spinning = true
		cmd = tea.Batch(cmd, m.spin.Tick)
	}
	return m, cmd
}

func (m *model) working() bool { return m.busy || m.loads > 0 }

func (m *model) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tickMsg:
		return tea.Batch(m.load(), m.tick())
	case loadedMsg:
		m.loads = max(0, m.loads-1)
		m.loadedMsg(msg)
	case doneMsg:
		m.busy = false
		m.finish(msg.text, msg.err)
		return m.load()
	case tea.KeyPressMsg:
		switch {
		case msg.String() == "ctrl+c":
			return tea.Quit
		case m.busy:
			return nil
		case m.confirm != nil:
			return m.answer(msg.String())
		}
		return m.keyPress(msg)
	}
	return nil
}

// finish shows the end of a form; one left unfilled says nothing.
func (m *model) finish(text string, err error) {
	switch {
	case errors.Is(err, huh.ErrUserAborted):
		m.message, m.failed = "", false
	case err != nil:
		m.message, m.failed = err.Error(), true
	default:
		m.message, m.failed = text, false
	}
}

func (m *model) loadedMsg(msg loadedMsg) {
	switch {
	case msg.tab == tabStatus || msg.tab == tabStorage:
		m.status, m.statusErr, m.loaded, m.refreshedAt = msg.status, msg.err, msg.err == nil, time.Now()
		if msg.err == nil {
			m.settings = msg.settings
		}
		m.track(m.refreshedAt)
	case msg.err != nil:
		m.message, m.failed = msg.err.Error(), true
	case msg.tab == tabAccounts:
		m.setUsers(msg.users)
		if m.view == viewSessions && msg.sessions != nil {
			m.sessions = msg.sessions
			m.sessionCursor = min(m.sessionCursor, max(0, len(m.sessions)-1))
		}
	case msg.tab == tabActivity:
		m.activity = msg.activity
		m.activityCursor = min(m.activityCursor, max(0, len(m.visibleActivity())-1))
	default:
		m.settings = msg.settings
	}
}

// setUsers keeps the cursor where it was, or puts it on the account a form just added.
func (m *model) setUsers(users []listusers.Row) {
	m.users = users
	if m.focus != "" {
		if !slices.ContainsFunc(m.visible(), func(row listusers.Row) bool { return row.Name == m.focus }) {
			m.filter = ""
		}
		m.cursor = max(0, slices.IndexFunc(m.visible(), func(row listusers.Row) bool { return row.Name == m.focus }))
		m.focus = ""
	}
	m.cursor = min(m.cursor, max(0, len(m.visible())-1))
	if _, ok := m.sheetRow(); m.view != viewList && !ok {
		m.view = viewList
	}
}

// sorts are the orders of the accounts, s goes to the next. The first is the base's: the oldest account first.
var sorts = []string{"created", "name", "notes", "storage", "active"}

// visible is the accounts whose name holds the filter, whatever its case, in the order of m.sort.
func (m *model) visible() []listusers.Row {
	rows := m.users
	if m.filter != "" {
		rows = nil
		for _, row := range m.users {
			if strings.Contains(strings.ToLower(row.Name), strings.ToLower(m.filter)) {
				rows = append(rows, row)
			}
		}
	}
	// The figures sort the biggest first, the zero last: the accounts to look at are on top.
	less := map[string]func(a, b listusers.Row) int{
		"name":    func(a, b listusers.Row) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) },
		"notes":   func(a, b listusers.Row) int { return cmp.Compare(b.Notes, a.Notes) },
		"storage": func(a, b listusers.Row) int { return cmp.Compare(b.Storage(), a.Storage()) },
		"active":  func(a, b listusers.Row) int { return b.LastActive.Compare(a.LastActive) },
	}[m.sort]
	if less == nil {
		return rows
	}
	return slices.SortedStableFunc(slices.Values(rows), less)
}

func (m *model) selected() (listusers.Row, bool) {
	rows := m.visible()
	if m.cursor < 0 || m.cursor >= len(rows) {
		return listusers.Row{}, false
	}
	return rows[m.cursor], true
}

// sheetRow is the account of the sheet, as last read.
func (m *model) sheetRow() (listusers.Row, bool) {
	i := slices.IndexFunc(m.users, func(row listusers.Row) bool { return row.Name == m.sheet })
	if i < 0 {
		return listusers.Row{}, false
	}
	return m.users[i], true
}

// setFilter changes the filter and keeps the cursor on the account it was on, when that one is still shown.
func (m *model) setFilter(text string) {
	name := ""
	if row, ok := m.selected(); ok {
		name = row.Name
	}
	m.filter = text
	m.cursor = max(0, slices.IndexFunc(m.visible(), func(row listusers.Row) bool { return row.Name == name }))
}

func (m *model) keyPress(msg tea.KeyPressMsg) tea.Cmd {
	key := msg.String()
	switch {
	case m.tab == tabAccounts && m.filtering:
		return m.filterKey(msg)
	case m.tab == tabActivity && m.filtering:
		return m.activityFilterKey(msg)
	case key == "q":
		return tea.Quit
	case m.tab == tabAccounts && m.view == viewSheet:
		return m.sheetKey(key)
	case m.tab == tabAccounts && m.view == viewPlans:
		return m.planKey(key)
	case m.tab == tabAccounts && m.view == viewSessions:
		return m.sessionKey(key)
	case m.tab == tabStatus && m.serviceSheet:
		return m.serviceSheetKey(key)
	}
	switch key {
	case "tab", "right":
		return m.show((m.tab + 1) % tab(len(tabNames)))
	case "shift+tab", "left":
		return m.show((m.tab + tab(len(tabNames)) - 1) % tab(len(tabNames)))
	case "1", "2", "3", "4", "5":
		return m.show(tab(key[0] - '1'))
	}
	switch m.tab {
	case tabStatus:
		return m.statusKey(key)
	case tabAccounts:
		return m.accountKey(key)
	case tabStorage:
		return m.storageKey(key)
	case tabSettings:
		return m.settingKey(key)
	case tabActivity:
		return m.activityKey(key)
	}
	return nil
}

// show changes the tab and reads it at once.
func (m *model) show(to tab) tea.Cmd {
	m.tab, m.message, m.failed = to, "", false
	return m.load()
}

// page is how many rows pgup and pgdn move.
func (m *model) page() int {
	if m.height <= 0 {
		return pageRows
	}
	return max(1, m.room())
}

// step moves a cursor over n rows by the key: up and down, pgup and pgdn.
func (m *model) step(cursor *int, n int, key string) {
	by := map[string]int{"up": -1, "k": -1, "down": 1, "j": 1, "pgup": -m.page(), "pgdown": m.page()}[key]
	*cursor = max(0, min(n-1, *cursor+by))
}

func (m *model) filterKey(msg tea.KeyPressMsg) tea.Cmd {
	switch key := msg.String(); key {
	case "esc":
		m.filtering = false
		m.setFilter("")
	case "enter":
		m.filtering = false
	case "backspace":
		if runes := []rune(m.filter); len(runes) > 0 {
			m.setFilter(string(runes[:len(runes)-1]))
		}
	case "up", "down", "pgup", "pgdown":
		m.step(&m.cursor, len(m.visible()), key)
	default:
		m.setFilter(m.filter + msg.Text)
	}
	return nil
}

// track notes since when each service fails, as this screen sees it: a problem is dated by the first reading that has it.
func (m *model) track(now time.Time) {
	for _, service := range servicesOf(m.status, m.settings, m.statusErr, now) {
		if _, failing := m.failing[service.name]; service.level != levelBad {
			delete(m.failing, service.name)
		} else if !failing {
			m.failing[service.name] = now
		}
	}
}

func (m *model) statusKey(key string) tea.Cmd {
	switch key {
	case "up", "k", "down", "j":
		m.step(&m.service, serviceRows, key)
	case "enter":
		m.serviceSheet, m.sheetCursor = true, 0
	case "r":
		return m.recheck()
	}
	return nil
}

// recheck reads everything again at once, in place of waiting for the next tick.
func (m *model) recheck() tea.Cmd {
	m.message, m.failed = "", false
	return m.load()
}

func (m *model) serviceSheetKey(key string) tea.Cmd {
	switch key {
	case "up", "k", "down", "j":
		m.step(&m.sheetCursor, len(m.serviceActions()), key)
	case "esc":
		m.serviceSheet = false
	case "r":
		return m.recheck()
	case "enter":
		return m.serviceAction()
	}
	return nil
}

// serviceActions are the rows of the sheet of the service selected: serve's parts can be turned on or off and
// restarted from here; postgres and silo are third parties in their own containers (the sheet then tells the command
// to run on the host).
func (m *model) serviceActions() []string {
	toggle := func(on bool) string {
		if on {
			return "Turn off"
		}
		return "Turn on"
	}
	switch m.service {
	case svcAPI:
		if m.status.Running {
			return []string{"Restart", "Recheck"}
		}
	case svcMCP:
		return []string{toggle(m.settings.McpEnabled), "Restart", "Recheck"}
	case svcWeb:
		// Without a --web folder there is nothing to turn on or off.
		if server := m.status.Server; server != nil && server.WebAddr != "" {
			return []string{toggle(m.settings.WebEnabled), "Recheck"}
		}
	}
	return []string{"Recheck"}
}

// serviceAction does the action of the sheet selected, after a y.
func (m *model) serviceAction() tea.Cmd {
	part := map[int]string{svcAPI: "API", svcMCP: "MCP", svcWeb: "web app"}[m.service]
	switch action := m.serviceActions()[m.sheetCursor]; action {
	case "Turn on", "Turn off":
		return m.ask("Turn the "+part+" "+strings.TrimPrefix(action, "Turn ")+"?", func() tea.Cmd { return m.toggle(m.service == svcWeb) })
	case "Restart":
		if !m.status.Running {
			m.message, m.failed = "serve is not running: nothing to restart", true
			return nil
		}
		order := map[int]string{svcAPI: restartserver.API, svcMCP: restartserver.MCP}[m.service]
		return m.ask("Restart the "+part+"?", func() tea.Cmd {
			return m.do("Asked serve to restart the "+part, restartserver.Process(m.ctx, m.db, order))
		})
	}
	return m.recheck()
}

// toggle switches mcp_enabled, or web_enabled: a running serve applies it at once.
func (m *model) toggle(web bool) tea.Cmd {
	if web {
		enabled := !m.settings.WebEnabled
		return m.do(fmt.Sprintf("web_enabled: %t", enabled), editserversettings.Process(m.ctx, m.db, editserversettings.Input{WebEnabled: &enabled}))
	}
	enabled := !m.settings.McpEnabled
	return m.do(fmt.Sprintf("mcp_enabled: %t", enabled), editserversettings.Process(m.ctx, m.db, editserversettings.Input{McpEnabled: &enabled}))
}

// storageKey cleans up now, after a y: the hourly round of serve, at once.
func (m *model) storageKey(key string) tea.Cmd {
	switch key {
	case "enter", "space":
		return m.ask("Clean up now?", func() tea.Cmd {
			return m.run(func() (string, error) { return cleanedText, m.clean(m.ctx) })
		})
	case "r":
		return m.recheck()
	}
	return nil
}

func (m *model) accountKey(key string) tea.Cmd {
	switch key {
	case "up", "k", "down", "j", "pgup", "pgdown":
		m.step(&m.cursor, len(m.visible()), key)
	case "enter":
		if row, ok := m.selected(); ok {
			m.view, m.sheet, m.sheetCursor = viewSheet, row.Name, 0
		}
	case "/":
		m.filtering = true
	case "esc":
		m.setFilter("")
	case "s":
		// Like the filter, the cursor stays on its account.
		name := ""
		if row, ok := m.selected(); ok {
			name = row.Name
		}
		m.sort = next(sorts, m.sort)
		m.cursor = max(0, slices.IndexFunc(m.visible(), func(row listusers.Row) bool { return row.Name == name }))
	case "a":
		return m.leave(formAction{kind: formAddUser})
	}
	return nil
}

func (m *model) sheetKey(key string) tea.Cmd {
	switch key {
	case "up", "k", "down", "j":
		m.step(&m.sheetCursor, sheetRows, key)
	case "esc":
		m.view = viewList
	case "enter":
		return m.choose()
	}
	return nil
}

// choose does the row of the sheet selected: a plan is chosen next, a password or the name to purge or delete asked by a form, the others confirmed.
func (m *model) choose() tea.Cmd {
	user, ok := m.sheetRow()
	if !ok {
		m.view = viewList
		return nil
	}
	switch m.sheetCursor {
	case sheetPlan:
		m.view, m.planCursor = viewPlans, max(0, slices.Index(domain.Plans, user.Plan))
	case sheetReset:
		return m.leave(formAction{kind: formResetPassword, name: user.Name})
	case sheetToggle:
		if user.Disabled {
			return m.do("Enabled "+user.Name, enableuser.Process(m.ctx, m.db, user.Name))
		}
		return m.ask(fmt.Sprintf("Disable %s?", user.Name), func() tea.Cmd {
			return m.do("Disabled "+user.Name, disableuser.Process(m.ctx, m.db, user.Name))
		})
	case sheetRevoke:
		return m.ask(fmt.Sprintf("Log %s out of every device?", user.Name), func() tea.Cmd { return m.revoke(user.Name) })
	case sheetSessions:
		m.view, m.sessions, m.sessionCursor = viewSessions, nil, 0
		return m.load()
	case sheetPurge:
		return m.leave(formAction{kind: formPurgeUser, name: user.Name})
	case sheetDelete:
		if m.onlyAdmin(user) {
			return nil
		}
		return m.leave(formAction{kind: formDeleteUser, name: user.Name})
	default:
		m.view, m.activityName, m.activityFilter, m.activityCursor = viewList, user.Name, "", 0
		return m.show(tabActivity)
	}
	return nil
}

// onlyAdmin is an admin account no other one backs up: it cannot be deleted (deleteuser counts the disabled ones too).
func (m *model) onlyAdmin(user listusers.Row) bool {
	return user.Admin && !slices.ContainsFunc(m.users, func(row listusers.Row) bool { return row.Admin && row.Name != user.Name })
}

func (m *model) revoke(name string) tea.Cmd {
	revoke := revokesessions.Process(m.ctx, m.db, name)
	return m.run(func() (string, error) {
		revoke.Run()
		if revoke.HasErr() {
			return "", revoke.GetErr()
		}
		result := revoke.GetResult()
		return fmt.Sprintf("Revoked %d sessions and %d tokens of %s", result.Sessions, result.Tokens, name), nil
	})
}

func (m *model) planKey(key string) tea.Cmd {
	switch key {
	case "up", "k", "down", "j":
		m.step(&m.planCursor, len(domain.Plans), key)
	case "esc":
		m.view = viewSheet
	case "enter":
		m.view = viewSheet
		user, ok := m.sheetRow()
		if plan := domain.Plans[m.planCursor]; ok && plan != user.Plan {
			return m.ask(fmt.Sprintf("Change the plan of %s from %s to %s?", user.Name, user.Plan, plan), func() tea.Cmd {
				return m.run(func() (string, error) {
					_, err := setPlan(m.ctx, m.db, user.Name, plan)
					return fmt.Sprintf("The plan of %s is %s", user.Name, plan), err
				})
			})
		}
	}
	return nil
}

func (m *model) settingKey(key string) tea.Cmd {
	switch key {
	case "up", "k", "down", "j":
		m.step(&m.setting, settingRows, key)
	case "enter", "space":
		if m.setting == rowRotate {
			return m.leave(formAction{kind: formRotateSecret})
		}
		return m.change()
	}
	return nil
}

// answer ends a confirmation: only "y" does the action.
func (m *model) answer(key string) tea.Cmd {
	asked := m.confirm
	m.confirm = nil
	if key != "y" {
		return nil
	}
	return asked.act()
}

func (m *model) ask(ask string, act func() tea.Cmd) tea.Cmd {
	m.confirm = &pending{ask: ask, act: act}
	return nil
}

// leave quits the program for a form, which runs before the program starts again.
func (m *model) leave(action formAction) tea.Cmd {
	m.action = action
	return tea.Quit
}

// change switches the setting selected to its next value: a running server applies it at once.
func (m *model) change() tea.Cmd {
	var input editserversettings.Input
	var text string
	switch m.setting {
	case rowMCP, rowWeb:
		return m.toggle(m.setting == rowWeb)
	case rowAddUserMode:
		mode := next(domain.AddUserModes, m.settings.AddUserMode)
		input, text = editserversettings.Input{AddUserMode: &mode}, "add_user_mode: "+mode
	case rowInactive:
		after := next(domain.InactiveAccounts, m.settings.InactiveAccounts)
		input, text = editserversettings.Input{InactiveAccounts: &after}, "inactive_accounts: "+after
	default:
		lifetime := next(lifetimes, m.settings.CLITokenLifetime)
		input, text = editserversettings.Input{CLITokenLifetime: &lifetime}, "cli_token_lifetime: "+lifetime
	}
	return m.do(text, editserversettings.Process(m.ctx, m.db, input))
}

// next is the value after current in options, the first one at the end or when current is unknown.
func next(options []string, current string) string {
	return options[(slices.Index(options, current)+1)%len(options)]
}

// do runs a process in the background, then reads the tab again.
func (m *model) do(text string, p process) tea.Cmd {
	return m.run(func() (string, error) {
		p.Run()
		if p.HasErr() {
			return "", p.GetErr()
		}
		return text, nil
	})
}

func (m *model) run(act func() (string, error)) tea.Cmd {
	m.message, m.failed, m.busy = "Working…", false, true
	return func() tea.Msg {
		text, err := act()
		return doneMsg{text: text, err: err}
	}
}

func (m *model) tick() tea.Cmd {
	return tea.Tick(m.interval, func(time.Time) tea.Msg { return tickMsg{} })
}

// load reads what the tab shown needs. The status tab holds the settings too: the MCP and the web app are compared
// with their settings. The storage tab reads the status, which holds its figures.
func (m *model) load() tea.Cmd {
	shown, activity := m.tab, listactivity.Input{Name: m.activityName, Period: m.period, Limit: activityLimit}
	sheet, sessions := m.sheet, m.view == viewSessions
	m.loads++
	return func() tea.Msg {
		msg := loadedMsg{tab: shown}
		switch shown {
		case tabStatus, tabStorage:
			status := readserverstatus.Process(m.ctx, m.db, m.connect)
			status.Run()
			msg.status, msg.err = status.GetResult(), errOf(status)
			if msg.err == nil {
				msg.settings, msg.err = m.readSettings()
			}
		case tabAccounts:
			users := listusers.Process(m.ctx, m.db)
			users.Run()
			msg.users, msg.err = users.GetResult(), errOf(users)
			if sessions && msg.err == nil {
				msg.sessions, msg.err = readSessions(m.ctx, m.db, sheet)
			}
		case tabActivity:
			entries := listactivity.Process(m.ctx, m.db, activity)
			entries.Run()
			msg.activity, msg.err = entries.GetResult(), errOf(entries)
		default:
			msg.settings, msg.err = m.readSettings()
		}
		return msg
	}
}

func (m *model) readSettings() (domain.ServerSettings, error) {
	settings := readserversettings.Process(m.ctx, m.db, nil)
	settings.Run()
	return settings.GetResult(), errOf(settings)
}

func errOf(p process) error {
	if p.HasErr() {
		return p.GetErr()
	}
	return nil
}
