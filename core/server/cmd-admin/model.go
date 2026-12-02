package cmdadmin

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"github.com/cyril-fl/tide/core/domain"
	"github.com/cyril-fl/tide/core/services/process/disableuser"
	"github.com/cyril-fl/tide/core/services/process/editserversettings"
	"github.com/cyril-fl/tide/core/services/process/enableuser"
	"github.com/cyril-fl/tide/core/services/process/listusers"
	"github.com/cyril-fl/tide/core/services/process/readserversettings"
	"github.com/cyril-fl/tide/core/services/process/readserverstatus"
	"github.com/cyril-fl/tide/core/services/process/revokesessions"
	"github.com/cyril-fl/tide/core/services/silo"
	"github.com/uptrace/bun"
)

// refreshEvery is how often the tab shown reads the base again.
const refreshEvery = 5 * time.Second

// lifetimes are the values of cli_token_lifetime, in the order the admin cycles through them.
var lifetimes = []string{"7d", "30d", "90d", "1y", "never"}

type tab int

const (
	tabStatus tab = iota
	tabAccounts
	tabSettings
)

var tabNames = []string{"Status", "Accounts", "Settings"}

// formKind is what the admin does in a form, outside the screen: the program quits, the form runs, then it starts again.
type formKind int

const (
	formNone formKind = iota
	formAddUser
	formResetPassword
	formRotateSecret
)

type formAction struct {
	kind formKind
	name string // the account of formResetPassword
}

// pending is a destructive action waiting for a "y".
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

	status    readserverstatus.Status
	statusErr error // the base cannot be read
	loaded    bool  // status holds a reading

	users    []listusers.Row
	cursor   int
	settings domain.ServerSettings
	setting  int // the setting selected

	confirm *pending
	busy    bool   // an action runs: only ctrl+c is heard, so none can start twice
	focus   string // the account the cursor goes to when the list is read
	message string // result of the last action
	failed  bool   // message is an error
	action  formAction
}

func newModel(ctx context.Context, db bun.IDB, connect func(context.Context) (silo.Store, error), clean func(context.Context) error) *model {
	return &model{ctx: ctx, db: db, connect: connect, clean: clean, interval: refreshEvery}
}

func (m *model) Init() tea.Cmd {
	return tea.Batch(m.load(), m.tick())
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tickMsg:
		return m, tea.Batch(m.load(), m.tick())
	case loadedMsg:
		m.loadedMsg(msg)
	case doneMsg:
		m.busy = false
		m.finish(msg.text, msg.err)
		return m, m.load()
	case tea.KeyPressMsg:
		if m.busy && msg.String() != "ctrl+c" {
			return m, nil
		}
		if m.confirm != nil {
			return m, m.answer(msg.String())
		}
		return m.updateKeys(msg.String())
	}
	return m, nil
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
	if msg.tab == tabStatus {
		m.status, m.statusErr, m.loaded = msg.status, msg.err, msg.err == nil
		return
	}
	if msg.err != nil {
		m.message, m.failed = msg.err.Error(), true
		return
	}
	if msg.tab == tabAccounts {
		m.users = msg.users
		m.cursor = min(m.cursor, max(0, len(m.users)-1))
		if i := slices.IndexFunc(m.users, func(row listusers.Row) bool { return row.Name == m.focus }); i >= 0 {
			m.cursor = i
		}
		m.focus = ""
	} else {
		m.settings = msg.settings
	}
}

func (m *model) updateKeys(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "tab", "right":
		return m, m.show((m.tab + 1) % tab(len(tabNames)))
	case "shift+tab", "left":
		return m, m.show((m.tab + tab(len(tabNames)) - 1) % tab(len(tabNames)))
	case "1", "2", "3":
		return m, m.show(tab(key[0] - '1'))
	case "up", "k":
		m.move(-1)
	case "down", "j":
		m.move(1)
	default:
		switch m.tab {
		case tabAccounts:
			return m, m.accountKey(key)
		case tabSettings:
			return m, m.settingKey(key)
		}
	}
	return m, nil
}

// show changes the tab and reads it at once.
func (m *model) show(to tab) tea.Cmd {
	m.tab, m.message, m.failed = to, "", false
	return m.load()
}

func (m *model) move(by int) {
	switch m.tab {
	case tabAccounts:
		m.cursor = max(0, min(len(m.users)-1, m.cursor+by))
	case tabSettings:
		m.setting = max(0, min(2, m.setting+by))
	}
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

func (m *model) selected() (listusers.Row, bool) {
	if m.cursor < 0 || m.cursor >= len(m.users) {
		return listusers.Row{}, false
	}
	return m.users[m.cursor], true
}

func (m *model) accountKey(key string) tea.Cmd {
	if key == "a" {
		return m.leave(formAction{kind: formAddUser})
	}
	user, ok := m.selected()
	if !ok {
		return nil
	}
	switch key {
	case "r":
		return m.ask(fmt.Sprintf("Reset the password of %s and log it out everywhere?", user.Name), func() tea.Cmd {
			return m.leave(formAction{kind: formResetPassword, name: user.Name})
		})
	case "d":
		if user.Disabled {
			return m.do("Enabled "+user.Name, enableuser.Process(m.ctx, m.db, user.Name))
		}
		return m.ask(fmt.Sprintf("Disable %s?", user.Name), func() tea.Cmd {
			return m.do("Disabled "+user.Name, disableuser.Process(m.ctx, m.db, user.Name))
		})
	case "s":
		return m.ask(fmt.Sprintf("Log %s out of every device?", user.Name), func() tea.Cmd {
			revoke := revokesessions.Process(m.ctx, m.db, user.Name)
			return m.run(func() (string, error) {
				revoke.Run()
				if revoke.HasErr() {
					return "", revoke.GetErr()
				}
				result := revoke.GetResult()
				return fmt.Sprintf("Revoked %d sessions and %d tokens of %s", result.Sessions, result.Tokens, user.Name), nil
			})
		})
	}
	return nil
}

func (m *model) settingKey(key string) tea.Cmd {
	switch key {
	case "enter", "space":
		return m.change()
	case "c":
		return m.ask("Clean up now?", func() tea.Cmd {
			return m.run(func() (string, error) { return "Cleaned up", m.clean(m.ctx) })
		})
	case "r":
		return m.ask("Rotate the secret?", func() tea.Cmd { return m.leave(formAction{kind: formRotateSecret}) })
	}
	return nil
}

// change switches the setting selected to its next value: a running server applies it at once.
func (m *model) change() tea.Cmd {
	var input editserversettings.Input
	var text string
	switch m.setting {
	case 0:
		enabled := !m.settings.McpEnabled
		input, text = editserversettings.Input{McpEnabled: &enabled}, fmt.Sprintf("mcp_enabled: %t", enabled)
	case 1:
		mode := next(domain.AddUserModes, m.settings.AddUserMode)
		input, text = editserversettings.Input{AddUserMode: &mode}, "add_user_mode: "+mode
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

// load reads what the tab shown needs.
func (m *model) load() tea.Cmd {
	shown := m.tab
	return func() tea.Msg {
		msg := loadedMsg{tab: shown}
		switch shown {
		case tabStatus:
			status := readserverstatus.Process(m.ctx, m.db, m.connect)
			status.Run()
			msg.status, msg.err = status.GetResult(), errOf(status)
		case tabAccounts:
			users := listusers.Process(m.ctx, m.db)
			users.Run()
			msg.users, msg.err = users.GetResult(), errOf(users)
		default:
			settings := readserversettings.Process(m.ctx, m.db, nil)
			settings.Run()
			msg.settings, msg.err = settings.GetResult(), errOf(settings)
		}
		return msg
	}
}

func errOf(p process) error {
	if p.HasErr() {
		return p.GetErr()
	}
	return nil
}
