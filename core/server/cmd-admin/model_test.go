package cmdadmin

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/cyril-fl/tide/core/domain"
	"github.com/cyril-fl/tide/core/services/postgrey"
	"github.com/cyril-fl/tide/core/services/process/createsession"
	"github.com/cyril-fl/tide/core/services/process/disableuser"
	"github.com/cyril-fl/tide/core/services/process/listusers"
	"github.com/cyril-fl/tide/core/services/process/readserversettings"
	"github.com/cyril-fl/tide/core/services/process/writeserverstatus"
	"github.com/cyril-fl/tide/core/services/silo"
	"github.com/cyril-fl/tide/core/services/testaccount"
)

// adminModel is a model on a rolled-back transaction, with an account of its own selected in the accounts tab.
// The clean function counts its calls.
func adminModel(t *testing.T) (*model, string, *int) {
	t.Helper()
	ctx := setup(t)
	outer, err := postgrey.GetDb().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { outer.Rollback() })
	ctx, tx := testaccount.New(t, ctx, outer)

	var name string
	if err := tx.NewSelect().Model((*domain.User)(nil)).Column("name").Where("id = ?", domain.UserID(ctx)).Scan(ctx, &name); err != nil {
		t.Fatal(err)
	}
	cleaned := 0
	connect := func(context.Context) (silo.Store, error) { return silo.NewMemory(), nil }
	m := newModel(ctx, tx, connect, func(context.Context) error { cleaned++; return nil })
	m.interval = 0
	return m, name, &cleaned
}

// settle runs a command like the program would, feeding its messages back to the model. A tick is not fed back: it
// would start the next one for ever.
func settle(m *model, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case nil, tickMsg:
	case tea.BatchMsg:
		for _, each := range msg {
			settle(m, each)
		}
	default:
		_, next := m.Update(msg)
		settle(m, next)
	}
}

func press(m *model, key string) tea.Cmd {
	var msg tea.KeyPressMsg
	switch key {
	case "enter":
		msg = tea.KeyPressMsg{Code: tea.KeyEnter}
	case "tab":
		msg = tea.KeyPressMsg{Code: tea.KeyTab}
	case "shift+tab":
		msg = tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	case "up":
		msg = tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		msg = tea.KeyPressMsg{Code: tea.KeyDown}
	case "esc":
		msg = tea.KeyPressMsg{Code: tea.KeyEscape}
	case "ctrl+c":
		msg = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	default:
		msg = tea.KeyPressMsg{Code: rune(key[0]), Text: key}
	}
	_, cmd := m.Update(msg)
	return cmd
}

// type presses the keys, running each command to its end.
func typeKeys(m *model, keys ...string) {
	for _, key := range keys {
		settle(m, press(m, key))
	}
}

// open shows the tab, read from the base, with the cursor on the account of the test.
func open(m *model, name string, to tab) {
	m.tab = to
	settle(m, m.load())
	if i := slices.IndexFunc(m.users, func(row listusers.Row) bool { return row.Name == name }); i >= 0 {
		m.cursor = i
	}
}

func user(t *testing.T, m *model, name string) listusers.Row {
	t.Helper()
	open(m, name, tabAccounts)
	row, ok := m.selected()
	if !ok || row.Name != name {
		t.Fatalf("account %s not listed: %+v", name, m.users)
	}
	return row
}

func TestNavigate(t *testing.T) {
	m, _, _ := adminModel(t)

	typeKeys(m, "tab")
	if m.tab != tabAccounts {
		t.Errorf("tab = %d after tab, want accounts", m.tab)
	}
	typeKeys(m, "tab", "tab")
	if m.tab != tabStatus {
		t.Errorf("tab = %d after three tabs, want the first again", m.tab)
	}
	typeKeys(m, "shift+tab")
	if m.tab != tabSettings {
		t.Errorf("tab = %d after shift+tab, want the last", m.tab)
	}
	typeKeys(m, "2")
	if m.tab != tabAccounts || len(m.users) == 0 {
		t.Errorf("tab = %d, users = %d after 2, want accounts, read", m.tab, len(m.users))
	}
	typeKeys(m, "up", "up")
	if m.cursor != 0 {
		t.Errorf("cursor = %d after up, want 0 (bounded)", m.cursor)
	}
	for range m.users {
		typeKeys(m, "down")
	}
	if m.cursor != len(m.users)-1 {
		t.Errorf("cursor = %d after down, want the last of %d", m.cursor, len(m.users))
	}

	if msg := press(m, "q")(); msg != tea.Quit() {
		t.Errorf("q sent %v, want quit", msg)
	}
}

// The status tab shows what serve publishes, and says so when the base cannot be read.
func TestStatusTab(t *testing.T) {
	m, _, _ := adminModel(t)

	if view := ansi.Strip(m.View().Content); !strings.Contains(view, "Loading") {
		t.Errorf("before the first reading:\n%s", view)
	}
	published := writeserverstatus.Process(m.ctx, m.db, domain.ServerStatus{Version: "v9.9.9", StartedAt: time.Now(), HeartbeatAt: time.Now(), APIAddr: "127.0.0.1:8080"})
	published.Run()
	if published.HasErr() {
		t.Fatal(published.GetErr())
	}
	settle(m, m.Init())
	view := ansi.Strip(m.View().Content)
	for _, want := range []string{"serve: running, v9.9.9", "api: 127.0.0.1:8080", "silo: reachable", "accounts: "} {
		if !strings.Contains(view, want) {
			t.Errorf("status missing %q:\n%s", want, view)
		}
	}

	canceled, cancel := context.WithCancel(m.ctx)
	cancel()
	m.ctx = canceled
	settle(m, m.load())
	if view := ansi.Strip(m.View().Content); !strings.Contains(view, "Base unreachable") || strings.Contains(view, "serve:") {
		t.Errorf("unreachable base:\n%s", view)
	}
	m.ctx = context.Background()
	_, tick := m.Update(tickMsg{})
	settle(m, tick)
	if m.statusErr != nil {
		t.Errorf("the next tick still fails: %v", m.statusErr)
	}
}

// A destructive action asks first, and only a "y" does it; enabling does not ask.
func TestAccountActions(t *testing.T) {
	m, name, _ := adminModel(t)
	user(t, m, name)

	typeKeys(m, "d")
	if m.confirm == nil || !strings.Contains(m.confirm.ask, "Disable "+name) {
		t.Fatalf("confirm = %+v, want the question to disable", m.confirm)
	}
	typeKeys(m, "n")
	if m.confirm != nil || user(t, m, name).Disabled {
		t.Fatal("n must cancel: the account is still enabled")
	}

	typeKeys(m, "d", "y")
	if !user(t, m, name).Disabled || m.message != "Disabled "+name {
		t.Errorf("after d, y: disabled = %v, message %q; want disabled", user(t, m, name).Disabled, m.message)
	}
	if view := ansi.Strip(m.View().Content); !strings.Contains(view, "d Enable") || !strings.Contains(view, "disabled") {
		t.Errorf("the view of a disabled account:\n%s", view)
	}
	typeKeys(m, "d")
	if m.confirm != nil || user(t, m, name).Disabled || m.message != "Enabled "+name {
		t.Errorf("after d on a disabled account: confirm = %v, message %q; want it enabled at once", m.confirm, m.message)
	}

	session := &domain.Session{UserID: domain.UserID(m.ctx), TokenHash: "h-" + t.Name(), ExpiresAt: time.Now().Add(createsession.Lifetime)}
	if _, err := m.db.NewInsert().Model(session).Exec(m.ctx); err != nil {
		t.Fatal(err)
	}
	if got := user(t, m, name).Sessions; got != 1 {
		t.Fatalf("sessions = %d, want 1", got)
	}
	typeKeys(m, "s", "esc")
	if got := user(t, m, name).Sessions; got != 1 {
		t.Fatalf("sessions = %d after esc, want 1: the question was canceled", got)
	}
	typeKeys(m, "s", "y")
	if got := user(t, m, name).Sessions; got != 0 || m.message != "Revoked 1 sessions and 0 tokens of "+name {
		t.Errorf("sessions = %d, message %q; want 0 and the count", got, m.message)
	}

	m.users[m.cursor].Name += "-nobody"
	typeKeys(m, "d", "y")
	if !m.failed || !strings.HasPrefix(m.message, disableuser.ErrNotFound.Error()) {
		t.Errorf("a refused action: failed = %v, message %q; want the error shown", m.failed, m.message)
	}
}

// The forms leave the screen: add, reset (after a confirmation) and rotate, then the base shows what they did.
func TestAccountForms(t *testing.T) {
	m, name, _ := adminModel(t)
	user(t, m, name)

	_, quit := m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if m.action.kind != formAddUser || quit() != tea.Quit() {
		t.Fatalf("a: action = %+v, want the add form and a quit", m.action)
	}
	keys(t, "added-"+name+"\r", "a password\r", "a password\r")
	text, err := m.runForm(m.action)
	m.finish(text, err)
	if err != nil || m.message != "Created account added-"+name || m.failed {
		t.Fatalf("add form: message %q, err = %v", m.message, err)
	}
	m.tab = tabAccounts
	settle(m, m.load())
	if row, ok := m.selected(); !ok || row.Name != "added-"+name {
		t.Errorf("cursor on %+v, want the account just added", row)
	}

	m.action = formAction{}
	typeKeys(m, "r")
	if m.confirm == nil || m.action.kind != formNone {
		t.Fatalf("r: confirm = %+v, action = %+v; want a question first", m.confirm, m.action)
	}
	typeKeys(m, "y")
	if m.action != (formAction{kind: formResetPassword, name: "added-" + name}) {
		t.Fatalf("r, y: action = %+v, want the reset form of the account", m.action)
	}
	keys(t, "another password\r", "another password\r")
	m.finish(m.runForm(m.action))
	if m.failed || !strings.HasPrefix(m.message, "Reset the password of added-"+name) {
		t.Fatalf("reset form: message %q", m.message)
	}
	login := createsession.Process(m.ctx, m.db, createsession.Input{Name: "added-" + name, Password: "another password"})
	login.Run()
	if login.HasErr() {
		t.Errorf("log in with the new password: %v", login.GetErr())
	}

	keys(t, "\x03")
	m.finish(m.runForm(formAction{kind: formAddUser}))
	if m.message != "" || m.failed {
		t.Errorf("an aborted form: message %q, failed = %v; want nothing said", m.message, m.failed)
	}
}

// A setting changes at once through its process, cycling through its values.
func TestSettingsTab(t *testing.T) {
	m, _, cleaned := adminModel(t)
	open(m, "", tabSettings)
	stored := func() domain.ServerSettings {
		read := readserversettings.Process(m.ctx, m.db, nil)
		read.Run()
		if read.HasErr() {
			t.Fatal(read.GetErr())
		}
		return read.GetResult()
	}
	before := stored()

	typeKeys(m, "enter")
	if got := stored(); got.McpEnabled == before.McpEnabled || m.settings.McpEnabled != got.McpEnabled || m.failed {
		t.Errorf("enter on mcp_enabled: stored %+v, shown %+v, message %q", got, m.settings, m.message)
	}
	typeKeys(m, "enter", "down", "space")
	if got := stored(); got.McpEnabled != before.McpEnabled || got.AddUserMode == before.AddUserMode {
		t.Errorf("enter again, then space on add_user_mode: stored %+v, was %+v", got, before)
	}
	typeKeys(m, "down", "enter")
	if got := stored(); got.CLITokenLifetime == before.CLITokenLifetime || m.message != "cli_token_lifetime: "+got.CLITokenLifetime {
		t.Errorf("enter on cli_token_lifetime: stored %+v, message %q", got, m.message)
	}
	typeKeys(m, "down", "down")
	if m.setting != 2 {
		t.Errorf("setting = %d, want it bounded at 2", m.setting)
	}

	typeKeys(m, "c", "n")
	if *cleaned != 0 {
		t.Fatal("n must not clean")
	}
	typeKeys(m, "c", "y")
	if *cleaned != 1 || m.message != "Cleaned up" {
		t.Errorf("cleaned %d times, message %q; want once", *cleaned, m.message)
	}
	failing := newModel(m.ctx, m.db, m.connect, func(context.Context) error { return errors.New("silo down") })
	failing.interval = 0
	failing.tab = tabSettings
	typeKeys(failing, "c", "y")
	if !failing.failed || failing.message != "silo down" {
		t.Errorf("a failing clean: message %q, failed = %v", failing.message, failing.failed)
	}

	typeKeys(m, "r", "y")
	if m.action.kind != formRotateSecret {
		t.Fatalf("r, y: action = %+v, want the rotate form", m.action)
	}
	keys(t, "not the old secret\r")
	m.finish(m.runForm(m.action))
	if m.message == "" {
		t.Error("the rotate form said nothing")
	}
}

// Every cycle value is one the server accepts.
func TestLifetimesAreValid(t *testing.T) {
	for _, lifetime := range lifetimes {
		settings := readserversettings.Defaults()
		settings.CLITokenLifetime = lifetime
		if err := readserversettings.Check(settings); err != nil {
			t.Errorf("%s: %v", lifetime, err)
		}
	}
	if got := next([]string{"a", "b"}, "b"); got != "a" {
		t.Errorf("next after the last = %q, want the first", got)
	}
	if got := next([]string{"a", "b"}, "?"); got != "a" {
		t.Errorf("next after an unknown value = %q, want the first", got)
	}
}

// Narrow terminal: no line is wider than 60 columns, on every tab, and the footer lists the keys of the tab.
func TestViewsFitNarrow(t *testing.T) {
	m, name, _ := adminModel(t)
	m.width, m.height = 60, 24
	writeStatus := writeserverstatus.Process(m.ctx, m.db, domain.ServerStatus{Version: "v1.4.0", StartedAt: time.Now(), HeartbeatAt: time.Now(), APIAddr: "127.0.0.1:8080", MCPAddr: "127.0.0.1:8081"})
	writeStatus.Run()

	for to, wantKeys := range map[tab][]string{
		tabStatus:   {"q Quit"},
		tabAccounts: {"a Add", "r Reset", "d Disable", "s Revoke", "q Quit"},
		tabSettings: {"↳ Change", "c Clean now", "r Rotate secret", "q Quit"},
	} {
		open(m, name, to)
		view := ansi.Strip(m.View().Content)
		for _, line := range strings.Split(view, "\n") {
			if ansi.StringWidth(line) > 60 {
				t.Errorf("tab %d: %q is %d columns wide:\n%s", to, line, ansi.StringWidth(line), view)
			}
		}
		for _, want := range wantKeys {
			if !strings.Contains(view, want) {
				t.Errorf("tab %d: footer lacks %q:\n%s", to, want, view)
			}
		}
		if strings.Count(view, "\n")+1 > 24 {
			t.Errorf("tab %d: %d lines, want at most the 24 of the terminal:\n%s", to, strings.Count(view, "\n")+1, view)
		}
	}
}

// While an action runs, only ctrl+c is heard: a second clean or rotate cannot start.
func TestBusyIgnoresKeys(t *testing.T) {
	m, _, cleaned := adminModel(t)
	open(m, "", tabSettings)

	typeKeys(m, "c")
	cmd := press(m, "y") // the clean is running, its end not yet fed back
	if !m.busy || cmd == nil {
		t.Fatalf("busy = %v, cmd = %v; want an action running", m.busy, cmd)
	}
	for _, key := range []string{"c", "r", "enter", "tab", "q"} {
		if again := press(m, key); again != nil || m.confirm != nil || m.tab != tabSettings || m.action.kind != formNone {
			t.Fatalf("%s while busy: cmd %v, confirm %v, tab %d, action %+v; want it ignored", key, again, m.confirm, m.tab, m.action)
		}
	}
	if quit := press(m, "ctrl+c"); quit == nil {
		t.Error("ctrl+c while busy must still quit")
	}

	settle(m, cmd)
	if m.busy || *cleaned != 1 {
		t.Errorf("busy = %v, cleaned %d times; want it done once", m.busy, *cleaned)
	}
	typeKeys(m, "c", "y")
	if *cleaned != 2 {
		t.Errorf("cleaned %d times, want a new clean once the first ended", *cleaned)
	}
}
