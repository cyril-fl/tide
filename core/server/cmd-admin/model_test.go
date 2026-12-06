package cmdadmin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/activity"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/createapitoken"
	"github.com/cyril-fl/tide/v2/core/services/process/createnote"
	"github.com/cyril-fl/tide/v2/core/services/process/createsession"
	"github.com/cyril-fl/tide/v2/core/services/process/deleteuser"
	"github.com/cyril-fl/tide/v2/core/services/process/disableuser"
	"github.com/cyril-fl/tide/v2/core/services/process/listsessions"
	"github.com/cyril-fl/tide/v2/core/services/process/listusers"
	"github.com/cyril-fl/tide/v2/core/services/process/readserversettings"
	"github.com/cyril-fl/tide/v2/core/services/process/readserverstatus"
	"github.com/cyril-fl/tide/v2/core/services/process/writeserverstatus"
	"github.com/cyril-fl/tide/v2/core/services/silo"
	"github.com/cyril-fl/tide/v2/core/services/testaccount"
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
	case nil, tickMsg, spinner.TickMsg:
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
	special := map[string]tea.KeyPressMsg{
		"enter":     {Code: tea.KeyEnter},
		"tab":       {Code: tea.KeyTab},
		"shift+tab": {Code: tea.KeyTab, Mod: tea.ModShift},
		"up":        {Code: tea.KeyUp},
		"down":      {Code: tea.KeyDown},
		"left":      {Code: tea.KeyLeft},
		"pgup":      {Code: tea.KeyPgUp},
		"pgdown":    {Code: tea.KeyPgDown},
		"backspace": {Code: tea.KeyBackspace},
		"esc":       {Code: tea.KeyEscape},
		"ctrl+c":    {Code: 'c', Mod: tea.ModCtrl},
	}
	msg, ok := special[key]
	if !ok {
		msg = tea.KeyPressMsg{Code: rune(key[0]), Text: key}
	}
	_, cmd := m.Update(msg)
	return cmd
}

// typeKeys presses the keys, running each command to its end.
func typeKeys(m *model, keys ...string) {
	for _, key := range keys {
		settle(m, press(m, key))
	}
}

// open shows the tab, read from the base, with the cursor on the account of the test.
func open(m *model, name string, to tab) {
	m.tab, m.view = to, viewList
	settle(m, m.load())
	if i := slices.IndexFunc(m.visible(), func(row listusers.Row) bool { return row.Name == name }); i >= 0 {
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

// sheetOf opens the sheet of the account of the test.
func sheetOf(t *testing.T, m *model, name string) listusers.Row {
	t.Helper()
	row := user(t, m, name)
	typeKeys(m, "enter")
	if m.view != viewSheet || m.sheet != name {
		t.Fatalf("enter: view %d, sheet %q; want the sheet of %s", m.view, m.sheet, name)
	}
	return row
}

// pick selects a row of the sheet and presses enter.
func pick(m *model, row int) {
	m.sheetCursor = row
	typeKeys(m, "enter")
}

func text(m *model) string { return marked(m.View().Content) }

// marked strips the colors of a view, the chosen row marked with a › in place of its accent: one column into the
// margin, where the highlight begins. The first line is left alone, its tab shown has the accent too.
func marked(view string) string {
	accent := strings.SplitN(selected.Render("x"), "x", 2)[0]
	lines := strings.Split(view, "\n")
	for i := 1; i < len(lines); i++ {
		if strings.Contains(lines[i], accent) {
			plain := ansi.Strip(lines[i])
			lines[i] = plain[:1] + "›" + plain[2:]
		}
	}
	return ansi.Strip(strings.Join(lines, "\n"))
}

// addAccounts makes n accounts of a name that holds prefix, in the transaction of the model.
func addAccounts(t *testing.T, m *model, prefix string, n int) {
	t.Helper()
	for i := range n {
		account := domain.User{Name: fmt.Sprintf("%s-%03d", prefix, i), PasswordHash: "-"}
		if _, err := m.db.NewInsert().Model(&account).Exec(m.ctx); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNavigate(t *testing.T) {
	m, _, _ := adminModel(t)

	typeKeys(m, "tab")
	if m.tab != tabAccounts {
		t.Errorf("tab = %d after tab, want accounts", m.tab)
	}
	typeKeys(m, "tab", "tab", "tab", "tab")
	if m.tab != tabStatus {
		t.Errorf("tab = %d after five tabs, want the first again", m.tab)
	}
	typeKeys(m, "shift+tab")
	if m.tab != tabActivity {
		t.Errorf("tab = %d after shift+tab, want the last", m.tab)
	}
	typeKeys(m, "left")
	if m.tab != tabSettings {
		t.Errorf("tab = %d after left, want settings", m.tab)
	}
	typeKeys(m, "4", "2")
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
	typeKeys(m, "pgup")
	if m.cursor != max(0, len(m.users)-1-pageRows) {
		t.Errorf("cursor = %d after pgup of %d rows", m.cursor, len(m.users))
	}

	if msg := press(m, "q")(); msg != tea.Quit() {
		t.Errorf("q sent %v, want quit", msg)
	}
}

// The service rows give the same columns for each part: state, version, address and ping. The MCP and the web app are
// compared with their settings and asked; a third party that fails says why in a word.
func TestServiceRows(t *testing.T) {
	now := time.Now()
	t.Setenv("POSTGRES_HOST", "note-postgres")
	t.Setenv("PORT", "5432")
	running := &domain.ServerStatus{Version: "v1.49.0", StartedAt: now.Add(-3 * time.Hour), APIAddr: "127.0.0.1:8080", APIListen: ":8080",
		MCPAddr: "127.0.0.1:8081", MCPListen: ":8081", WebAddr: "/web", WebOn: true}
	answered := readserverstatus.Probe{Tried: true, OK: true, Latency: 2 * time.Millisecond}
	healthy := readserverstatus.Status{Server: running, Running: true, API: answered, MCP: answered, Web: answered,
		Postgres: readserverstatus.Postgres{Latency: 4 * time.Millisecond, Version: "18.1 (Debian 18.1-1)"},
		Silo:     readserverstatus.Silo{OK: true, Latency: 11 * time.Millisecond, Endpoint: "note-silo:9000"}}
	with := func(change func(*readserverstatus.Status, *domain.ServerSettings)) (readserverstatus.Status, domain.ServerSettings) {
		status, settings := healthy, domain.ServerSettings{McpEnabled: true, WebEnabled: true}
		server := *running
		status.Server = &server
		change(&status, &settings)
		return status, settings
	}

	for name, test := range map[string]struct {
		change func(*readserverstatus.Status, *domain.ServerSettings)
		err    error
		want   []string
	}{
		"healthy": {func(*readserverstatus.Status, *domain.ServerSettings) {}, nil, []string{
			"     NAME      STATE    VERSION  ADDRESS               PING",
			" › ● api       running  v1.49.0  127.0.0.1:8080        2 ms", "● mcp       running  v1.49.0  127.0.0.1:8081        2 ms",
			"● web       running  v1.49.0  127.0.0.1:8080        2 ms", "● postgres  running  18.1     note-postgres:5432    4 ms",
			"● silo      running  -        note-silo:9000        11 ms", " Tide", " Services"}},
		"base unreachable": {func(s *readserverstatus.Status, _ *domain.ServerSettings) { s.Server = nil }, errors.New("dial tcp: connection refused"), []string{
			"○ api       unknown", "○ mcp       unknown", "○ web       unknown", "✕ postgres  refused", "● silo      running", "connection refused"}},
		"silo down": {func(s *readserverstatus.Status, _ *domain.ServerSettings) {
			s.Silo = readserverstatus.Silo{Error: "dial tcp 10.0.0.3:9000: i/o timeout", Endpoint: "note-silo:9000"}
		}, nil, []string{"✕ silo      timeout"}},
		"api errors": {func(s *readserverstatus.Status, _ *domain.ServerSettings) {
			s.Server.Errors = []domain.ServerError{{At: now.Add(-time.Hour), Text: "old"}, {At: now.Add(-time.Minute), Text: "GET /api/notes 500"}}
		}, nil, []string{"✕ api       1 errors"}},
		"api no answer": {func(s *readserverstatus.Status, _ *domain.ServerSettings) {
			s.API = readserverstatus.Probe{Tried: true, Error: "connect: connection refused"}
		}, nil, []string{"✕ api       refused"}},
		"mcp off":            {func(_ *readserverstatus.Status, c *domain.ServerSettings) { c.McpEnabled = false }, nil, []string{"○ mcp       off"}},
		"mcp missing":        {func(s *readserverstatus.Status, _ *domain.ServerSettings) { s.Server.MCPListen = "" }, nil, []string{"✕ mcp       not serving"}},
		"web off":            {func(_ *readserverstatus.Status, c *domain.ServerSettings) { c.WebEnabled = false }, nil, []string{"○ web       off"}},
		"web without folder": {func(s *readserverstatus.Status, _ *domain.ServerSettings) { s.Server.WebAddr = "" }, nil, []string{"○ web       no folder"}},
		"web not found": {func(s *readserverstatus.Status, _ *domain.ServerSettings) {
			s.Web = readserverstatus.Probe{Tried: true, Error: "Not Found"}
		}, nil, []string{"✕ web       not found"}},
		"serve stopped": {func(s *readserverstatus.Status, _ *domain.ServerSettings) { s.Running = false }, nil, []string{
			"✕ api       stopped", "○ mcp       stopped", "○ web       stopped"}},
		"never started": {func(s *readserverstatus.Status, _ *domain.ServerSettings) { s.Server, s.Running = nil, false }, nil, []string{"✕ api       never run"}},
	} {
		m := newModel(context.Background(), nil, nil, nil)
		m.width = 60
		m.status, m.settings = with(test.change)
		m.statusErr, m.loaded = test.err, test.err == nil
		view := marked("\n" + m.statusView())
		for _, want := range test.want {
			if !strings.Contains(view, want) {
				t.Errorf("%s: lacks %q:\n%s", name, want, view)
			}
		}
		for _, line := range strings.Split(view, "\n") {
			if ansi.StringWidth(line) > 60 {
				t.Errorf("%s: %q is wider than 60", name, line)
			}
		}
	}
}

// The words of the state column, from the errors of the connections.
func TestReason(t *testing.T) {
	for err, want := range map[string]string{
		"dial tcp 127.0.0.1:9000: connect: connection refused":                  "refused",
		"context deadline exceeded":                                             "timeout",
		"dial tcp: lookup note-silo: no such host":                              "no host",
		"FATAL: password authentication failed for user notes (SQLSTATE=28P01)": "auth failed",
		"The Access Key Id you provided does not exist (InvalidAccessKeyId)":    "auth failed",
		"The specified bucket does not exist":                                   "no bucket",
		"":                                                                      "no answer",
		"something else":                                                        "error",
	} {
		if got := reason(err); got != want {
			t.Errorf("reason(%q) = %q, want %q", err, got, want)
		}
		if why(reason(err)) == "" {
			t.Errorf("no sentence for %q", reason(err))
		}
	}
}

// A failing service says, in its sheet, since when this screen has seen it fail.
func TestFailingSince(t *testing.T) {
	m := newModel(context.Background(), nil, nil, nil)
	m.width, m.loaded, m.tab, m.serviceSheet, m.service = 60, true, tabStatus, true, svcSilo
	m.status = readserverstatus.Status{Running: true, Server: &domain.ServerStatus{Version: "v1", StartedAt: time.Now()}, Silo: readserverstatus.Silo{Error: "connection refused"}}

	m.track(time.Now().Add(-2 * time.Minute))
	m.track(time.Now()) // still failing: the first reading dates it
	if view := text(m); !strings.Contains(view, "state     refused · 2m ago") || !strings.Contains(view, "Nothing listens there") {
		t.Errorf("a silo down for two minutes:\n%s", view)
	}

	m.status.Silo = readserverstatus.Silo{OK: true}
	m.track(time.Now())
	if _, failing := m.failing["silo"]; failing {
		t.Error("a silo that answers again is not failing")
	}
}

// The storage figures, the notes on them in a column of their own, and the accounts' line.
func TestStorageRows(t *testing.T) {
	status := readserverstatus.Status{
		Postgres: readserverstatus.Postgres{Size: 412 << 20},
		Usage:    readserverstatus.Usage{Files: 1840, FilesSize: 15<<30 + 300<<20, Orphans: 12, Trash: 38, TrashSize: 210 << 20, TrashRetentionDays: 30},
	}
	want := []storageRow{
		{"database", "412 MB", "-", ""},
		{"files", "15.3 GB", "1 840 files", "12 not cited"},
		{"trash", "210 MB", "38 items", "purged after 30 d"},
	}
	if got := storageRows(status); !slices.Equal(got, want) {
		t.Errorf("storage = %+v, want %+v", got, want)
	}
	status.Usage = readserverstatus.Usage{Files: 1, Trash: 1}
	if got := storageRows(status); got[1] != (storageRow{"files", "0 B", "1 file", ""}) || got[2].count != "1 item" || got[2].note != "kept for ever" {
		t.Errorf("one file, one item, kept for ever: %+v", got)
	}

	if got := accountsLine(204, 3, 5, 38); got != "204 accounts · 3 disabled · 5 online · 38 active 7d" {
		t.Errorf("accounts line = %q", got)
	}
	if got := accountsLine(1, 0, 0, 1); got != "1 account · 0 online · 1 active 7d" {
		t.Errorf("one account = %q", got)
	}
}

// The status tab shows what serve publishes and the usage, and says so when the base cannot be read.
func TestStatusTab(t *testing.T) {
	m, _, _ := adminModel(t)
	m.width = 60

	m.Init()
	if view := text(m); !strings.Contains(view, ansi.Strip(m.spin.View())) {
		t.Errorf("before the first reading, no spinner:\n%s", view)
	}
	m.loads = 0
	api := httptest.NewServer(http.NotFoundHandler()) // any answer: the CI has no API running
	t.Cleanup(api.Close)
	published := writeserverstatus.Process(m.ctx, m.db, domain.ServerStatus{Version: "v9.9.9", StartedAt: time.Now(), HeartbeatAt: time.Now(),
		APIAddr: strings.TrimPrefix(api.URL, "http://"), MCPAddr: "127.0.0.1:8081"})
	published.Run()
	if published.HasErr() {
		t.Fatal(published.GetErr())
	}
	settle(m, m.Init())
	view := text(m)
	for _, want := range []string{" › ● api", "v9.9.9", "● silo      running", "127.0.0.1:8081", "checked just now", "↑↓ Move", "⏎ Open", "r Recheck", "←→ Tab", "q Quit"} {
		if !strings.Contains(view, want) {
			t.Errorf("status missing %q:\n%s", want, view)
		}
	}

	canceled, cancel := context.WithCancel(m.ctx)
	cancel()
	m.ctx = canceled
	settle(m, m.load())
	view = text(m)
	if !strings.Contains(view, "✕ postgres  error") || !strings.Contains(view, "● silo      running") {
		t.Errorf("unreachable base:\n%s", view)
	}
	m.ctx = context.Background()
	_, tick := m.Update(tickMsg{})
	settle(m, tick)
	if m.statusErr != nil {
		t.Errorf("the next tick still fails: %v", m.statusErr)
	}
}

// The cursor moves over the five rows, enter opens the sheet of one, esc comes back, and r reads again.
func TestServiceCursorAndSheets(t *testing.T) {
	m, _, _ := adminModel(t)
	m.width = 60
	published := writeserverstatus.Process(m.ctx, m.db, domain.ServerStatus{Version: "v9.9.9", StartedAt: time.Now(), HeartbeatAt: time.Now(),
		APIAddr: "127.0.0.1:8080", APIListen: ":8080", MCPAddr: "127.0.0.1:8081", WebAddr: "/web",
		Errors: []domain.ServerError{{At: time.Now(), Text: "GET /api/notes 500 3ms"}}})
	published.Run()
	settle(m, m.Init())

	typeKeys(m, "up")
	if m.service != svcAPI {
		t.Errorf("up on the first row: %d", m.service)
	}
	typeKeys(m, "down", "j", "down", "down", "down")
	if m.service != svcSilo {
		t.Errorf("five moves down: %d, want the last row %d", m.service, svcSilo)
	}
	typeKeys(m, "k")
	if m.service != svcPostgres || !strings.Contains(text(m), " › ● postgres") {
		t.Errorf("k: row %d:\n%s", m.service, text(m))
	}

	for service, want := range map[int][]string{
		svcAPI:      {"Service api", "version", "v9.9.9", "listens", ":8080", "heartbeat", "Last errors", "GET /api/notes 500", "›Restart", "Recheck"},
		svcMCP:      {"Service mcp", "setting", "›Turn o", "Restart", "Recheck"},
		svcWeb:      {"Service web", "folder", "/web", "setting", "›Turn o", "Recheck"},
		svcPostgres: {"Service postgres", "version", "database", "connections", "latency", "›Recheck"},
		svcSilo:     {"Service silo", "endpoint", "bucket", "files", "latency", "›Recheck"},
	} {
		m.service = service
		typeKeys(m, "enter")
		view := text(m)
		for _, want := range append(want, "state", "⏎ Choose", "⎋ Back") {
			if !strings.Contains(view, want) {
				t.Errorf("sheet of row %d lacks %q:\n%s", service, want, view)
			}
		}
		if strings.Contains(view, "On the host") {
			t.Errorf("a service the screen can handle shows no host command:\n%s", view)
		}
		typeKeys(m, "esc")
		if m.serviceSheet || !strings.Contains(text(m), "Services") {
			t.Errorf("esc on the sheet of row %d: still open", service)
		}
	}

	before := m.refreshedAt
	time.Sleep(5 * time.Millisecond)
	typeKeys(m, "r")
	if !m.refreshedAt.After(before) {
		t.Error("r did not read the base again")
	}
	m.service = svcSilo
	typeKeys(m, "enter", "r")
	if !m.serviceSheet || !m.refreshedAt.After(before) {
		t.Error("r in a sheet reads again and keeps the sheet")
	}
	typeKeys(m, "enter")
	if !m.serviceSheet {
		t.Error("Recheck closed the sheet")
	}
}

// When the screen cannot help (postgres or silo down, serve stopped), the sheet gives the one command for the host.
func TestSheetOfAFailingServiceTellsTheHostCommand(t *testing.T) {
	m := newModel(context.Background(), nil, nil, nil)
	m.width, m.loaded, m.tab = 60, true, tabStatus
	m.status = readserverstatus.Status{Running: true, Server: &domain.ServerStatus{Version: "v1", StartedAt: time.Now()}, Silo: readserverstatus.Silo{Error: "connection refused"}}
	m.settings = domain.ServerSettings{WebEnabled: true}
	m.serviceSheet = true

	for service, want := range map[int]string{svcSilo: "make restart S=silo", svcAPI: "", svcPostgres: ""} {
		m.service = service
		if got := m.restartCommand(); got != want {
			t.Errorf("row %d: command %q, want %q", service, got, want)
		}
	}
	m.service = svcSilo
	if view := text(m); !strings.Contains(view, "On the host: make restart S=silo") || !strings.Contains(view, "error") {
		t.Errorf("sheet of a silo down:\n%s", view)
	}

	m.status.Running = false
	m.service = svcAPI
	if got := m.restartCommand(); got != "make restart S=notes" {
		t.Errorf("api stopped: %q", got)
	}
	if actions := m.serviceActions(); !slices.Equal(actions, []string{"Recheck"}) {
		t.Errorf("api stopped offers %v, want Recheck only", actions)
	}
	m.service, m.status.Running = svcWeb, true
	if actions := m.serviceActions(); !slices.Equal(actions, []string{"Recheck"}) || !strings.Contains(text(m), "serve runs without --web") {
		t.Errorf("web without a folder offers %v, want Recheck only and why:\n%s", actions, text(m))
	}
	m.statusErr = errors.New("connection refused")
	m.service = svcPostgres
	if got := m.restartCommand(); got != "make restart S=postgres" {
		t.Errorf("postgres unreachable: %q", got)
	}
}

// The web app's sheet turns it on and off through web_enabled, the api's restarts it, each after a y.
func TestWebAndAPISheetActions(t *testing.T) {
	m, _, _ := adminModel(t)
	m.width = 60
	published := writeserverstatus.Process(m.ctx, m.db, domain.ServerStatus{Version: "v9.9.9", StartedAt: time.Now(), HeartbeatAt: time.Now(), APIAddr: "127.0.0.1:8080", WebAddr: "/web"})
	published.Run()
	settle(m, m.Init())
	enabled := m.settings.WebEnabled

	m.service = svcWeb
	typeKeys(m, "enter", "enter")
	if m.confirm == nil || !strings.Contains(text(m), "Turn the web app "+map[bool]string{true: "off", false: "on"}[enabled]+"? y/n") {
		t.Fatalf("the toggle asks first: confirm %v\n%s", m.confirm, text(m))
	}
	typeKeys(m, "y")
	if m.settings.WebEnabled == enabled || m.failed || m.message != fmt.Sprintf("web_enabled: %t", !enabled) {
		t.Errorf("y: setting %t, message %q; want web_enabled flipped", m.settings.WebEnabled, m.message)
	}

	typeKeys(m, "esc")
	m.service = svcAPI
	typeKeys(m, "enter", "enter")
	if m.confirm == nil || !strings.Contains(text(m), "Restart the API? y/n") {
		t.Fatalf("restart asks first: %v\n%s", m.confirm, text(m))
	}
	typeKeys(m, "y")
	if m.failed || m.message != "Asked serve to restart the API" {
		t.Errorf("restart: message %q, failed %t", m.message, m.failed)
	}
}

// The MCP's sheet turns it on and off through mcp_enabled, and asks serve to restart it, each after a y; serve not
// running, there is nothing to restart.
func TestMCPSheetActions(t *testing.T) {
	m, _, _ := adminModel(t)
	m.width = 60
	published := writeserverstatus.Process(m.ctx, m.db, domain.ServerStatus{Version: "v9.9.9", StartedAt: time.Now(), HeartbeatAt: time.Now(), APIAddr: "127.0.0.1:8080"})
	published.Run()
	settle(m, m.Init())
	enabled := m.settings.McpEnabled
	m.service = svcMCP

	typeKeys(m, "enter", "enter")
	if m.confirm == nil || !strings.Contains(text(m), "Turn the MCP "+map[bool]string{true: "off", false: "on"}[enabled]+"? y/n") {
		t.Fatalf("the toggle asks first: confirm %v\n%s", m.confirm, text(m))
	}
	typeKeys(m, "n")
	if m.settings.McpEnabled != enabled {
		t.Error("n changed the setting")
	}
	typeKeys(m, "enter", "y")
	if m.settings.McpEnabled == enabled || m.failed || m.message != fmt.Sprintf("mcp_enabled: %t", !enabled) {
		t.Errorf("y: setting %t, message %q; want mcp_enabled flipped", m.settings.McpEnabled, m.message)
	}
	if want := map[bool]string{true: "›Turn off", false: "›Turn on"}[m.settings.McpEnabled]; !strings.Contains(text(m), want) {
		t.Errorf("the sheet offers the other way once changed, want %q:\n%s", want, text(m))
	}

	typeKeys(m, "down", "enter")
	if m.confirm == nil || !strings.Contains(text(m), "Restart the MCP? y/n") {
		t.Fatalf("restart asks first: %v", m.confirm)
	}
	typeKeys(m, "y")
	if m.failed || m.message != "Asked serve to restart the MCP" {
		t.Errorf("restart: message %q, failed %t", m.message, m.failed)
	}

	m.status.Running = false
	typeKeys(m, "enter")
	if m.confirm != nil || !m.failed || m.message != "serve is not running: nothing to restart" {
		t.Errorf("restart with serve stopped: confirm %v, message %q", m.confirm, m.message)
	}
}

func TestNumbersAndDurations(t *testing.T) {
	for n, want := range map[int64]string{0: "0", 999: "999", 1000: "1 000", 51059: "51 059", 1234567: "1 234 567"} {
		if got := thousands(n); got != want {
			t.Errorf("thousands(%d) = %q, want %q", n, got, want)
		}
	}
	for d, want := range map[time.Duration]string{40 * time.Second: "40s", 12 * time.Minute: "12m", 3*time.Hour + 12*time.Minute: "3h12m", 53 * time.Hour: "2d5h"} {
		if got := short(d); got != want {
			t.Errorf("short(%s) = %q, want %q", d, got, want)
		}
	}
	for n, want := range map[int64]string{0: "0 B", 999: "999 B", 1536 * 1024: "1.5 MB", 412 << 20: "412 MB", 15<<30 + 300<<20: "15.3 GB"} {
		if got := size(n); got != want {
			t.Errorf("size(%d) = %q, want %q", n, got, want)
		}
	}
	if latency(0) != "<1 ms" || latency(4*time.Millisecond) != "4 ms" {
		t.Errorf("latency = %q, %q", latency(0), latency(4*time.Millisecond))
	}
}

// The filter keeps the accounts whose name holds it, says how many of how many, and keys typed in it are text.
func TestAccountFilter(t *testing.T) {
	m, name, _ := adminModel(t)
	prefix := fmt.Sprintf("flt%d", time.Now().UnixNano())
	addAccounts(t, m, prefix, 3)
	user(t, m, name)
	total := len(m.users)

	typeKeys(m, "/", "q", "a", "j")
	if !m.filtering || m.filter != "qaj" || m.tab != tabAccounts {
		t.Fatalf("filtering = %v, filter %q, tab %d; want q, a and j typed, not obeyed", m.filtering, m.filter, m.tab)
	}
	if view := text(m); !strings.Contains(view, "Filter: qaj▏") || !strings.Contains(view, fmt.Sprintf("0 of %d", total)) || !strings.Contains(view, "No account matches") {
		t.Errorf("a filter that keeps nothing:\n%s", view)
	}
	typeKeys(m, "backspace", "backspace", "backspace")
	typeKeys(m, strings.ToUpper(prefix[:1]), prefix[1:2])
	for _, key := range prefix[2:] {
		typeKeys(m, string(key))
	}
	view := text(m)
	if len(m.visible()) != 3 || !strings.Contains(view, fmt.Sprintf("3 of %d", total)) || !strings.Contains(view, prefix+"-000") || strings.Contains(view, name) {
		t.Errorf("filter %q, %d rows, want the 3 accounts, whatever the case:\n%s", m.filter, len(m.visible()), view)
	}
	typeKeys(m, "down", "enter")
	if m.filtering || m.filter != strings.ToUpper(prefix[:1])+prefix[1:] || m.cursor != 1 {
		t.Errorf("enter: filtering %v, filter %q, cursor %d; want the filter kept, the cursor moved", m.filtering, m.filter, m.cursor)
	}
	typeKeys(m, "enter")
	if m.view != viewSheet || m.sheet != prefix+"-001" {
		t.Errorf("enter on the filtered list: sheet %q, want the account under the cursor", m.sheet)
	}
	typeKeys(m, "esc", "esc")
	if m.filter != "" || len(m.visible()) != total || m.view != viewList {
		t.Errorf("esc clears the filter: %q, %d rows of %d", m.filter, len(m.visible()), total)
	}
	if row, _ := m.selected(); row.Name != prefix+"-001" {
		t.Errorf("the cursor is on %q after the filter was cleared, want the account it was on", row.Name)
	}

	typeKeys(m, "/", "x", "esc")
	if m.filtering || m.filter != "" {
		t.Errorf("esc while typing: filtering %v, filter %q; want both cleared", m.filtering, m.filter)
	}
	typeKeys(m, "/", "ctrl+c")
	if press(m, "ctrl+c") == nil {
		t.Error("ctrl+c must quit even in the filter")
	}
}

// s sorts the accounts: the figures biggest first, the name in the alphabet, and the cursor stays on its account.
func TestAccountSort(t *testing.T) {
	m, name, _ := adminModel(t)
	addAccounts(t, m, fmt.Sprintf("srt%d", time.Now().UnixNano()), 3)
	user(t, m, name)
	m.users[0].FilesSize, m.users[1].FilesSize, m.users[2].FilesSize = 10, 30, 20
	picked := m.users[1].Name
	m.cursor = 1

	typeKeys(m, "s")
	if m.sort != "name" || !slices.IsSortedFunc(m.visible(), func(a, b listusers.Row) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) }) {
		t.Errorf("sort %q, want the names in the alphabet", m.sort)
	}
	if row, _ := m.selected(); row.Name != picked {
		t.Errorf("the cursor is on %q after the sort, want %q", row.Name, picked)
	}
	typeKeys(m, "s", "s")
	if rows := m.visible(); m.sort != "storage" || rows[0].Storage() != 30 || rows[1].Storage() != 20 {
		t.Errorf("sort %q: storages %d, %d first, want 30 then 20", m.sort, rows[0].Storage(), rows[1].Storage())
	}
	if view := text(m); !strings.Contains(view, "STORAGE") || !strings.Contains(view, "s Sort: storage") {
		t.Errorf("the table and its hint do not name the storage sort:\n%s", view)
	}
	typeKeys(m, "s", "s")
	if m.sort != "created" {
		t.Errorf("sort %q, want the cycle back to created", m.sort)
	}
}

// Many accounts: the list scrolls with the cursor and never holds more than the height allows, names are cut at 60
// columns and shown whole on a wide terminal.
func TestAccountListScrolls(t *testing.T) {
	m, name, _ := adminModel(t)
	prefix := fmt.Sprintf("scr%d", time.Now().UnixNano())
	addAccounts(t, m, prefix, 120)
	long := prefix + "-with-a-very-long-account-name"
	if _, err := m.db.NewInsert().Model(&domain.User{Name: long, PasswordHash: "-"}).Exec(m.ctx); err != nil {
		t.Fatal(err)
	}
	user(t, m, name)
	m.width, m.height = 70, 20
	typeKeys(m, "/")
	for _, key := range prefix {
		typeKeys(m, string(key))
	}
	typeKeys(m, "enter")

	shown := func() []string {
		var names []string
		for _, line := range strings.Split(text(m), "\n") {
			if strings.HasPrefix(strings.TrimLeft(line, "› "), "scr") {
				names = append(names, line)
			}
		}
		return names
	}
	for step := range 121 {
		view := text(m)
		if lines := strings.Count(view, "\n") + 1; lines > 20 {
			t.Fatalf("step %d: %d lines for a terminal of 20:\n%s", step, lines, view)
		}
		row, _ := m.selected()
		if !strings.Contains(view, "›"+row.Name[:min(len(row.Name), 8)]) {
			t.Fatalf("step %d: the cursor on %s is not in view:\n%s", step, row.Name, view)
		}
		typeKeys(m, "down")
	}
	if got := len(shown()); got != m.room() {
		t.Errorf("%d rows shown, want the %d the height holds", got, m.room())
	}
	if last, _ := m.selected(); last.Name != long {
		t.Errorf("the cursor is on %q after going down, want the last account %q", last.Name, long)
	}
	if view := text(m); !strings.Contains(view, "…") || strings.Contains(view, long) {
		t.Errorf("at 70 columns the long name must be cut:\n%s", view)
	}

	typeKeys(m, "pgup")
	if m.cursor != 121-1-m.page() {
		t.Errorf("cursor = %d after pgup, want a page up from the last", m.cursor)
	}
	typeKeys(m, "pgdown", "pgdown")
	if m.cursor != 120 {
		t.Errorf("cursor = %d after pgdown, want the last", m.cursor)
	}
	m.width = 120
	if view := text(m); !strings.Contains(view, long) {
		t.Errorf("on a wide terminal the name is whole:\n%s", view)
	}
}

// The sheet of an account: its plan, then the actions, each confirmed or not.
func TestAccountSheet(t *testing.T) {
	m, name, _ := adminModel(t)
	row := sheetOf(t, m, name)
	m.width, m.height = 60, 24

	view := text(m)
	for _, want := range []string{"Account " + name, "FIELD", "plan         " + row.Plan, "created", "last active", "sessions     0 · 0 tokens", "›Plan", row.Plan + " ›", "  Reset password", "  Disable", "  Revoke sessions", "  Sessions ›", "  Activity ›", "  Purge", "  Delete", "⏎ Choose", "⎋ Back"} {
		if !strings.Contains(view, want) {
			t.Errorf("the sheet lacks %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "Tide admin") {
		t.Errorf("the sheet replaces the tabs:\n%s", view)
	}

	// A plan: chosen among the plans, confirmed, then changed.
	typeKeys(m, "enter")
	if m.view != viewPlans || domain.Plans[m.planCursor] != row.Plan {
		t.Fatalf("view %d, cursor on %s; want the plans, on the current one", m.view, domain.Plans[m.planCursor])
	}
	for _, plan := range domain.Plans {
		if !strings.Contains(text(m), plan) {
			t.Errorf("the plans lack %s:\n%s", plan, text(m))
		}
	}
	target := domain.Plans[(m.planCursor+1)%len(domain.Plans)]
	typeKeys(m, "enter")
	if m.view != viewSheet || m.confirm != nil {
		t.Errorf("enter on the current plan: view %d, confirm %v; want back on the sheet, nothing asked", m.view, m.confirm)
	}
	typeKeys(m, "enter", "down", "enter")
	if m.confirm == nil || !strings.Contains(m.confirm.ask, fmt.Sprintf("Change the plan of %s from %s to %s?", name, row.Plan, target)) {
		t.Fatalf("confirm = %+v, want the question to change the plan", m.confirm)
	}
	typeKeys(m, "n")
	if got := user(t, m, name).Plan; got != row.Plan {
		t.Fatalf("plan = %s after n, want it kept", got)
	}
	sheetOf(t, m, name)
	typeKeys(m, "enter", "down", "enter", "y")
	if m.view != viewSheet || !strings.Contains(text(m), target+" ›") {
		t.Errorf("view %d, the sheet must show the new plan:\n%s", m.view, text(m))
	}
	if got := user(t, m, name).Plan; got != target || m.message != fmt.Sprintf("The plan of %s is %s", name, target) || m.failed {
		t.Errorf("plan = %s, message %q, failed %v; want %s", got, m.message, m.failed, target)
	}
	sheetOf(t, m, name)

	// Disable asks first, only y does it; Enable does not ask.
	pick(m, sheetToggle)
	if m.confirm == nil || !strings.Contains(m.confirm.ask, "Disable "+name) {
		t.Fatalf("confirm = %+v, want the question to disable", m.confirm)
	}
	typeKeys(m, "esc")
	if m.confirm != nil || user(t, m, name).Disabled {
		t.Fatal("esc must cancel: the account is still enabled")
	}
	sheetOf(t, m, name)
	pick(m, sheetToggle)
	typeKeys(m, "y")
	if !user(t, m, name).Disabled || m.message != "Disabled "+name {
		t.Errorf("after y: disabled = %v, message %q; want disabled", user(t, m, name).Disabled, m.message)
	}
	sheetOf(t, m, name)
	if view := text(m); !strings.Contains(view, "  Enable") || strings.Contains(view, "  Disable") {
		t.Errorf("the sheet of a disabled account:\n%s", view)
	}
	pick(m, sheetToggle)
	if m.confirm != nil || user(t, m, name).Disabled || m.message != "Enabled "+name {
		t.Errorf("enter on Enable: confirm = %v, message %q; want it enabled at once", m.confirm, m.message)
	}

	// Revoke sessions.
	session := &domain.Session{UserID: domain.UserID(m.ctx), TokenHash: "h-" + t.Name(), ExpiresAt: time.Now().Add(createsession.Lifetime)}
	if _, err := m.db.NewInsert().Model(session).Exec(m.ctx); err != nil {
		t.Fatal(err)
	}
	sheetOf(t, m, name)
	if got := user(t, m, name).Sessions; got != 1 {
		t.Fatalf("sessions = %d, want 1", got)
	}
	sheetOf(t, m, name)
	pick(m, sheetRevoke)
	typeKeys(m, "esc")
	if got := user(t, m, name).Sessions; got != 1 {
		t.Fatalf("sessions = %d after esc, want 1: the question was canceled", got)
	}
	sheetOf(t, m, name)
	pick(m, sheetRevoke)
	typeKeys(m, "y")
	if got := user(t, m, name).Sessions; got != 0 || m.message != "Revoked 1 sessions and 0 tokens of "+name {
		t.Errorf("sessions = %d, message %q; want 0 and the count", got, m.message)
	}

	// A refused action shows its error; the sheet of an account that is gone closes.
	sheetOf(t, m, name)
	m.sheet += "-nobody"
	m.users = append(m.users, listusers.Row{Name: m.sheet})
	pick(m, sheetToggle)
	typeKeys(m, "y")
	if !m.failed || !strings.HasPrefix(m.message, disableuser.ErrNotFound.Error()) {
		t.Errorf("a refused action: failed = %v, message %q; want the error shown", m.failed, m.message)
	}
	settle(m, m.load())
	if m.view != viewList {
		t.Errorf("view %d, want the list once the account is gone", m.view)
	}
}

// The sessions of an account, opened from its sheet: one row per session and token, enter revokes that one after a y,
// esc or n keeps it, the other stays.
func TestAccountSessions(t *testing.T) {
	m, name, _ := adminModel(t)
	m.width, m.height = 100, 24
	session := &domain.Session{UserID: domain.UserID(m.ctx), CreatedAt: time.Now().Add(-time.Hour), TokenHash: "h-" + t.Name(), ExpiresAt: time.Now().Add(createsession.Lifetime)}
	if _, err := m.db.NewInsert().Model(session).Returning("id").Exec(m.ctx); err != nil {
		t.Fatal(err)
	}
	api := createapitoken.Process(m.ctx, m.db, createapitoken.Input{Name: "my-script"})
	api.Run()
	if api.HasErr() {
		t.Fatal(api.GetErr())
	}

	sheetOf(t, m, name)
	pick(m, sheetSessions)
	view := text(m)
	for _, want := range []string{"KIND", "CLIENT", "LAST USED", "EXPIRES", "session", "web", "token", "my-script", "⎋ Back"} {
		if !strings.Contains(view, want) {
			t.Errorf("the sessions lack %q:\n%s", want, view)
		}
	}
	if m.view != viewSessions || len(m.sessions) != 2 || m.sessions[0].Kind != listsessions.KindToken {
		t.Fatalf("view %d, rows %+v; want the token then the session", m.view, m.sessions)
	}

	// Canceled, nothing goes.
	typeKeys(m, "enter")
	if m.confirm == nil || !strings.Contains(m.confirm.ask, "my-script") {
		t.Fatalf("confirm = %+v, want the question to revoke the token", m.confirm)
	}
	typeKeys(m, "n")
	if len(m.sessions) != 2 || user(t, m, name).Tokens != 1 {
		t.Fatalf("rows %+v after n, want both kept", m.sessions)
	}

	// The token goes, then the session.
	sheetOf(t, m, name)
	pick(m, sheetSessions)
	typeKeys(m, "enter", "y")
	if len(m.sessions) != 1 || m.sessions[0].Kind != listsessions.KindSession || m.message != `Revoked the token "my-script" of `+name {
		t.Fatalf("rows %+v, message %q; want the session left", m.sessions, m.message)
	}
	typeKeys(m, "enter", "y")
	if len(m.sessions) != 0 || !strings.Contains(text(m), "No session or token") {
		t.Errorf("rows %+v, want none:\n%s", m.sessions, text(m))
	}
	if got := user(t, m, name); got.Sessions != 0 || got.Tokens != 0 {
		t.Errorf("account = %+v, want no session nor token", got)
	}
}

// The forms leave the screen: add, reset (from the sheet, no question first) and rotate, then the base shows what they did.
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
	sheetOf(t, m, "added-"+name)
	pick(m, sheetReset)
	if m.confirm != nil || m.action != (formAction{kind: formResetPassword, name: "added-" + name}) {
		t.Fatalf("reset: confirm %+v, action = %+v; want the reset form of the account at once", m.confirm, m.action)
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

// Purge is a form too: the name typed, esc or a wrong name keeps the notes, then they go and the account stays. The
// model's transaction hands the account of its context to the process, so it empties its own account.
func TestAccountPurge(t *testing.T) {
	m, name, _ := adminModel(t)
	note := createnote.Process(m.ctx, m.db, createnote.Input{Content: "# A note to purge"})
	note.Run()
	if note.HasErr() {
		t.Fatal(note.GetErr())
	}
	notes := func() int { return user(t, m, name).Notes }
	if notes() != 1 {
		t.Fatalf("notes = %d, want 1", notes())
	}

	sheetOf(t, m, name)
	pick(m, sheetPurge)
	if m.confirm != nil || m.action != (formAction{kind: formPurgeUser, name: name}) {
		t.Fatalf("purge: confirm %+v, action = %+v; want the form of %s", m.confirm, m.action, name)
	}
	keys(t, "not the name\r", "\x03")
	m.finish(m.runForm(m.action))
	if notes() != 1 || m.failed || m.message != "" {
		t.Errorf("a name not typed: notes %d, message %q; want them kept", notes(), m.message)
	}
	keys(t, name+"\r")
	m.finish(m.runForm(m.action))
	if notes() != 0 || m.failed || m.message != "Emptied account "+name {
		t.Errorf("purge: notes %d, message %q, failed %v; want the notes gone", notes(), m.message, m.failed)
	}
}

// Delete is a form: the name of the account typed, esc or a wrong name keeps it, the last admin stays, and the cursor
// goes to the neighbour of the account gone.
func TestAccountDelete(t *testing.T) {
	m, name, _ := adminModel(t)
	addAccounts(t, m, "z-"+name, 3)
	m.sort = "name"
	neighbours := []string{"z-" + name + "-000", "z-" + name + "-001", "z-" + name + "-002"}
	exists := func(who string) bool {
		found, err := m.db.NewSelect().Model((*domain.User)(nil)).Where("name = ?", who).Exists(m.ctx)
		if err != nil {
			t.Fatal(err)
		}
		return found
	}
	deleteSheet := func(who string) {
		t.Helper()
		sheetOf(t, m, who)
		pick(m, sheetDelete)
		if m.action != (formAction{kind: formDeleteUser, name: who}) {
			t.Fatalf("delete: action = %+v; want the form of %s", m.action, who)
		}
	}

	// Left unconfirmed, nothing goes.
	deleteSheet(neighbours[1])
	keys(t, "not the name\r", "\x03")
	m.finish(m.runForm(m.action))
	if !exists(neighbours[1]) || m.failed || m.message != "" {
		t.Errorf("a name not typed: exists %v, message %q; want it kept", exists(neighbours[1]), m.message)
	}

	// The middle one: the cursor lands on the account after it, then on the one before at the end of the list.
	deleteSheet(neighbours[1])
	keys(t, neighbours[1]+"\r")
	m.finish(m.runForm(m.action))
	if exists(neighbours[1]) || m.failed || m.message != "Deleted account "+neighbours[1] {
		t.Fatalf("delete: exists %v, message %q, failed %v", exists(neighbours[1]), m.message, m.failed)
	}
	settle(m, m.load())
	if row, ok := m.selected(); m.view != viewList || !ok || row.Name != neighbours[2] {
		t.Errorf("view %d, cursor on %q; want the list, on %s", m.view, row.Name, neighbours[2])
	}
	deleteSheet(neighbours[2])
	keys(t, neighbours[2]+"\r")
	m.finish(m.runForm(m.action))
	settle(m, m.load())
	if row, _ := m.selected(); exists(neighbours[2]) || row.Name != neighbours[0] {
		t.Errorf("the last of the list gone: cursor on %q; want %s", row.Name, neighbours[0])
	}

	// The last admin stays, and the error is shown.
	if _, err := m.db.NewUpdate().Model((*domain.User)(nil)).Set("admin = (id = ?)", domain.UserID(m.ctx)).Where("true").Exec(m.ctx); err != nil {
		t.Fatal(err)
	}
	deleteSheet(name)
	keys(t, name+"\r")
	m.finish(m.runForm(m.action))
	if !exists(name) || !m.failed || !strings.HasPrefix(m.message, deleteuser.ErrLastAdmin.Error()) {
		t.Errorf("the last admin: exists %v, message %q, failed %v; want it refused", exists(name), m.message, m.failed)
	}
}

// The settings are rows, the actions too: arrows, then enter. The clean up says when it last ran.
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

	view := text(m)
	for _, want := range []string{"  Server", "›mcp_enabled", "  web_enabled", "  add_user_mode", "  cli_token_lifetime", "  inactive_accounts", "  Maintenance", "  Rotate secret", "⏎ Change"} {
		if !strings.Contains(view, want) {
			t.Errorf("the settings lack %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "Clean now") {
		t.Errorf("the clean up moved to the storage tab:\n%s", view)
	}

	typeKeys(m, "enter")
	if got := stored(); got.McpEnabled == before.McpEnabled || m.settings.McpEnabled != got.McpEnabled || m.failed {
		t.Errorf("enter on mcp_enabled: stored %+v, shown %+v, message %q", got, m.settings, m.message)
	}
	typeKeys(m, "enter", "down", "space")
	if got := stored(); got.McpEnabled != before.McpEnabled || got.WebEnabled == before.WebEnabled || m.message != fmt.Sprintf("web_enabled: %t", got.WebEnabled) {
		t.Errorf("enter again, then space on web_enabled: stored %+v, was %+v, message %q", got, before, m.message)
	}
	typeKeys(m, "space", "down", "space")
	if got := stored(); got.WebEnabled != before.WebEnabled || got.AddUserMode == before.AddUserMode {
		t.Errorf("space on add_user_mode: stored %+v, was %+v", got, before)
	}
	typeKeys(m, "space", "down", "enter")
	if got := stored(); got.CLITokenLifetime == before.CLITokenLifetime || m.message != "cli_token_lifetime: "+got.CLITokenLifetime {
		t.Errorf("enter on cli_token_lifetime: stored %+v, message %q", got, m.message)
	}
	typeKeys(m, "c")
	if m.confirm != nil || *cleaned != 0 || m.setting != rowLifetime {
		t.Errorf("c: confirm %v, cleaned %d; the letter keys are gone", m.confirm, *cleaned)
	}

	typeKeys(m, "down", "enter")
	if got := stored(); got.InactiveAccounts != "90d" || m.message != "inactive_accounts: 90d" {
		t.Errorf("enter on inactive_accounts: stored %+v, message %q; want never, then 90d", got, m.message)
	}
	typeKeys(m, "down", "down")
	if m.setting != rowRotate {
		t.Fatalf("setting = %d, want it bounded at the last row", m.setting)
	}
	typeKeys(m, "enter")
	if m.action.kind != formRotateSecret || m.confirm != nil {
		t.Fatalf("enter on Rotate secret: action = %+v, confirm %v; want the form", m.action, m.confirm)
	}
}

// The storage tab shows the figures, and cleans up now after a y; the last run is the one serve noted.
func TestStorageTab(t *testing.T) {
	m, _, cleaned := adminModel(t)
	m.width = 60
	open(m, "", tabStorage)
	view := text(m)
	for _, want := range []string{"database", "files", "trash", "›Clean now", "⏎ Clean now", "r Recheck", "q Quit"} {
		if !strings.Contains(view, want) {
			t.Errorf("storage lacks %q:\n%s", want, view)
		}
	}
	if !strings.Contains(view, "never run") {
		t.Errorf("no cleanup noted yet:\n%s", view)
	}

	typeKeys(m, "enter")
	if m.confirm == nil || m.confirm.ask != "Clean up now?" {
		t.Fatalf("confirm %+v; want the question to clean up", m.confirm)
	}
	typeKeys(m, "n")
	if *cleaned != 0 {
		t.Fatal("n must not clean")
	}
	typeKeys(m, "enter", "y")
	if *cleaned != 1 || m.message != "Cleaned up" {
		t.Errorf("cleaned %d times, message %q; want once", *cleaned, m.message)
	}

	noted := writeserverstatus.Process(m.ctx, m.db, domain.ServerStatus{Version: "v1", StartedAt: time.Now()})
	noted.Run()
	if _, err := m.db.ExecContext(m.ctx, "UPDATE server_status SET cleaned_at = ?", time.Now().Add(-42*time.Minute)); err != nil {
		t.Fatal(err)
	}
	settle(m, m.load())
	if view := text(m); !strings.Contains(view, "last run 42m ago") {
		t.Errorf("the cleanup serve noted:\n%s", view)
	}

	failing := newModel(m.ctx, m.db, m.connect, func(context.Context) error { return errors.New("silo down") })
	failing.interval = 0
	failing.tab = tabStorage
	typeKeys(failing, "enter", "y")
	if !failing.failed || failing.message != "silo down" {
		t.Errorf("a failing clean: message %q, failed = %v; want the error", failing.message, failing.failed)
	}
}

// The rotate form asks the old secret, then "rotate": anything else keeps the form, nothing is rotated.
func TestRotateFormNeedsRotate(t *testing.T) {
	m, _, _ := adminModel(t)

	keys(t, "not the old secret\r", "yes\r", "\x03")
	m.finish(m.runForm(formAction{kind: formRotateSecret}))
	if m.message != "" || m.failed {
		t.Errorf("a form left without typing rotate: message %q, failed %v; want nothing done", m.message, m.failed)
	}
	keys(t, "not the old secret\r", "rotate\r")
	m.finish(m.runForm(formAction{kind: formRotateSecret}))
	if m.failed || !strings.HasPrefix(m.message, "Sealed ") {
		t.Errorf("rotate typed: message %q, failed %v; want the rotation done (no account of the test holds a key to seal)", m.message, m.failed)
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

// Narrow terminal: no line is wider than 60 columns, nor the screen taller than its terminal, in every view, with a
// question or a long error below, and the footer lists the keys of the view.
func TestViewsFitNarrow(t *testing.T) {
	m, name, _ := adminModel(t)
	m.width, m.height = 60, 24
	addAccounts(t, m, "narrow-account-with-a-long-name", 2)
	writeStatus := writeserverstatus.Process(m.ctx, m.db, domain.ServerStatus{Version: "v1.4.0", StartedAt: time.Now(), HeartbeatAt: time.Now(), APIAddr: "127.0.0.1:8080", MCPAddr: "127.0.0.1:8081"})
	writeStatus.Run()

	check := func(label string, wantKeys ...string) {
		t.Helper()
		view := text(m)
		for _, line := range strings.Split(view, "\n") {
			if ansi.StringWidth(line) > 60 {
				t.Errorf("%s: %q is %d columns wide:\n%s", label, line, ansi.StringWidth(line), view)
			}
		}
		for _, want := range wantKeys {
			if !strings.Contains(view, want) {
				t.Errorf("%s: footer lacks %q:\n%s", label, want, view)
			}
		}
		if lines := strings.Count(view, "\n") + 1; lines > 24 {
			t.Errorf("%s: %d lines, want at most the 24 of the terminal:\n%s", label, lines, view)
		}
	}

	open(m, name, tabStatus)
	check("status", "checked", "⏎ Open", "r Recheck", "←→ Tab")
	typeKeys(m, "enter")
	check("service sheet", "⏎ Choose", "⎋ Back")
	typeKeys(m, "esc")
	open(m, name, tabStorage)
	check("storage", "⏎ Clean now", "q Quit")
	typeKeys(m, "enter")
	check("storage, question", "y Yes", "⎋ Cancel")
	typeKeys(m, "esc")
	open(m, name, tabSettings)
	check("settings", "⏎ Change", "←→ Tab", "q Quit")
	m.message, m.failed = "a long failure: "+strings.Repeat("the base said no, ", 8), true
	check("settings, error")
	m.message = ""
	open(m, name, tabAccounts)
	check("accounts", "⏎ Open", "/ Filter", "a Add", "q Quit", "NAME", "ACTIVE")
	typeKeys(m, "enter")
	check("sheet", "⏎ Choose", "⎋ Back")
	typeKeys(m, "enter")
	check("plans", "⏎ Choose", "⎋ Back", "PLAN")
	typeKeys(m, "esc", "esc", "/")
	check("filter", "⏎ Keep", "⎋ Clear")
	typeKeys(m, "esc")
	write := activity.WithSource(m.ctx, activity.MCP)
	if err := activity.Write(write, m.db, activity.Entry{Kind: activity.Edit, Title: strings.Repeat("a very long title ", 6)}); err != nil {
		t.Fatal(err)
	}
	open(m, name, tabActivity)
	check("activity", "p Period", "/ Filter", "q Quit", "WHEN", "FROM")
}

// The journal of an account, opened from its sheet: by period, filtered, then of every account.
func TestActivityTab(t *testing.T) {
	m, name, _ := adminModel(t)
	m.width, m.height = 80, 24
	app, cli := activity.WithSource(m.ctx, activity.App), activity.WithSource(m.ctx, activity.CLI)
	if err := activity.Write(app, m.db, activity.Entry{Kind: activity.Create, Title: "Groceries"}); err != nil {
		t.Fatal(err)
	}
	if err := activity.Write(cli, m.db, activity.Entry{Kind: activity.Import, Count: 4}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.db.NewRaw("UPDATE activities SET at = at - interval '10 days' WHERE user_id = ? AND kind = ?", domain.UserID(m.ctx), activity.Import).Exec(m.ctx); err != nil {
		t.Fatal(err)
	}

	sheetOf(t, m, name)
	if view := text(m); !strings.Contains(view, "Activity ›") {
		t.Errorf("the sheet lacks Activity:\n%s", view)
	}
	pick(m, sheetActivity)
	if m.tab != tabActivity || m.activityName != name || len(m.activity) != 1 {
		t.Fatalf("tab %d, account %q, %d entries; want the activity of %s over 7 days: the create only", m.tab, m.activityName, len(m.activity), name)
	}
	view := text(m)
	for _, want := range []string{name + " · last 7 days · 1 entries", "create", "Groceries", "app", "⎋ All accounts"} {
		if !strings.Contains(view, want) {
			t.Errorf("the tab lacks %q:\n%s", want, view)
		}
	}

	typeKeys(m, "p")
	if m.period != "30d" || len(m.activity) != 2 || !strings.Contains(text(m), "import (4 notes)") {
		t.Errorf("p: period %s, %d entries; want 30d and the import too:\n%s", m.period, len(m.activity), text(m))
	}
	typeKeys(m, "/", "g", "r", "o", "enter")
	if rows := m.visibleActivity(); len(rows) != 1 || rows[0].Title != "Groceries" {
		t.Errorf("filter gro: %+v, want Groceries only", rows)
	}
	typeKeys(m, "esc")
	if m.activityFilter != "" || m.activityName != name {
		t.Errorf("esc: filter %q, account %q; want the filter cleared, the account kept", m.activityFilter, m.activityName)
	}
	typeKeys(m, "esc")
	if m.activityName != "" || len(m.activity) < 2 {
		t.Errorf("esc again: account %q, %d entries; want every account", m.activityName, len(m.activity))
	}
}

// While an action runs, only ctrl+c is heard: a second clean or rotate cannot start.
func TestBusyIgnoresKeys(t *testing.T) {
	m, _, cleaned := adminModel(t)
	open(m, "", tabStorage)

	typeKeys(m, "enter")
	cmd := press(m, "y") // the clean is running, its end not yet fed back
	if !m.busy || cmd == nil {
		t.Fatalf("busy = %v, cmd = %v; want an action running", m.busy, cmd)
	}
	for _, key := range []string{"enter", "down", "tab", "q", "y"} {
		if again := press(m, key); again != nil || m.confirm != nil || m.tab != tabStorage || m.action.kind != formNone {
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
	typeKeys(m, "enter", "y")
	if *cleaned != 2 {
		t.Errorf("cleaned %d times, want a new clean once the first ended", *cleaned)
	}
}
