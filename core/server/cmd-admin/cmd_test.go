package cmdadmin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"charm.land/huh/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/cyril-fl/tide/v2/config"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/huhform"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/adduser"
	"github.com/cyril-fl/tide/v2/core/services/process/createnote"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
	"github.com/cyril-fl/tide/v2/core/services/process/createsession"
	"github.com/cyril-fl/tide/v2/core/services/process/deleteuser"
	"github.com/cyril-fl/tide/v2/core/services/process/editserversettings"
	"github.com/cyril-fl/tide/v2/core/services/process/edituser"
	"github.com/cyril-fl/tide/v2/core/services/process/listactivity"
	"github.com/cyril-fl/tide/v2/core/services/process/resetpassword"
	"github.com/cyril-fl/tide/v2/core/services/process/restartserver"
	"github.com/cyril-fl/tide/v2/core/services/silo"
	"github.com/cyril-fl/tide/v2/core/services/testlisten"
	"github.com/spf13/cobra"
)

// The commands commit on postgrey.GetDb(), not in a rolled-back transaction: each account made here is deleted
// at the end.
func setup(t *testing.T) context.Context {
	t.Helper()
	ctx := context.Background()
	env := postgrey.NewEnvironment()
	env.ReadEnv()
	db := env.Connect()
	schema := createschema.Process(ctx, db)
	schema.Run()
	if schema.HasErr() {
		t.Fatalf("create schema: %v", schema.GetErr())
	}
	previous := postgrey.GetDb()
	postgrey.SetDb(db)
	t.Cleanup(func() {
		postgrey.SetDb(previous)
		db.Close()
	})
	return ctx
}

func account(t *testing.T, ctx context.Context) string {
	t.Helper()
	name := fmt.Sprintf("test-%d", time.Now().UnixNano())
	t.Cleanup(func() {
		if _, err := postgrey.GetDb().NewDelete().Model((*domain.User)(nil)).Where("name = ?", name).Exec(ctx); err != nil {
			t.Errorf("delete %s: %v", name, err)
		}
	})
	return name
}

// keys types each field of the next huh forms, then waits: the form focuses the next field a key late, a key typed
// at once would land in the previous one.
func keys(t *testing.T, fields ...string) {
	t.Helper()
	reader, writer := io.Pipe()
	go func() {
		for _, field := range fields {
			if _, err := writer.Write([]byte(field)); err != nil {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	}()
	huhform.Input = reader
	t.Cleanup(func() {
		huhform.Input = nil
		writer.Close()
	})
}

// run calls a command as cobra does and returns what it printed. The password comes from stdin, or from the form
// once keys are given.
func run(t *testing.T, ctx context.Context, runE func(*cobra.Command, []string) error, stdin string, args ...string) (string, error) {
	t.Helper()
	command := &cobra.Command{}
	command.Flags().Bool("password-stdin", huhform.Input == nil, "")
	command.SetContext(ctx)

	in, inWriter, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	inWriter.WriteString(stdin)
	inWriter.Close()
	out, outWriter, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdinBefore, stdoutBefore := os.Stdin, os.Stdout
	os.Stdin, os.Stdout = in, outWriter
	defer func() { os.Stdin, os.Stdout = stdinBefore, stdoutBefore }()

	runErr := runE(command, args)
	outWriter.Close()
	printed, _ := io.ReadAll(out)
	return string(printed), runErr
}

func logIn(t *testing.T, ctx context.Context, name, password string) error {
	t.Helper()
	process := createsession.Process(ctx, postgrey.GetDb(), createsession.Input{Name: name, Password: password})
	process.Run()
	return process.GetErr()
}

func TestAddUser(t *testing.T) {
	ctx := setup(t)
	name := account(t, ctx)

	printed, err := run(t, ctx, AddUser, "a password\n", name)
	if err != nil || printed != "Successfully created account "+name+"\n" {
		t.Fatalf("printed %q, err = %v; want the account created", printed, err)
	}
	if err := logIn(t, ctx, name, "a password"); err != nil {
		t.Errorf("log in: %v; want the password read from stdin, without its newline", err)
	}

	for label, test := range map[string]struct {
		stdin string
		want  error
	}{
		"name taken":     {"another password\n", adduser.ErrNameTaken},
		"short password": {"short\n", adduser.ErrShortPassword},
		"no password":    {"", io.EOF},
	} {
		printed, err := run(t, ctx, AddUser, test.stdin, name)
		if !errors.Is(err, test.want) || printed != "" {
			t.Errorf("%s: printed %q, err = %v; want %v", label, printed, err, test.want)
		}
	}
}

func TestResetPassword(t *testing.T) {
	ctx := setup(t)
	name := account(t, ctx)
	if _, err := run(t, ctx, AddUser, "the old password\n", name); err != nil {
		t.Fatal(err)
	}

	printed, err := run(t, ctx, ResetPassword, "the new password\r\n", name)
	if err != nil || !strings.HasPrefix(printed, "Successfully reset the password of "+name) {
		t.Fatalf("printed %q, err = %v; want the password reset", printed, err)
	}
	if err := logIn(t, ctx, name, "the new password"); err != nil {
		t.Errorf("log in with the new password: %v", err)
	}
	if err := logIn(t, ctx, name, "the old password"); !errors.Is(err, createsession.ErrBadCredentials) {
		t.Errorf("log in with the old password: err = %v, want %v", err, createsession.ErrBadCredentials)
	}

	if _, err := run(t, ctx, ResetPassword, "the new password\n", name+"-nobody"); !errors.Is(err, resetpassword.ErrNotFound) {
		t.Errorf("unknown account: err = %v, want %v", err, resetpassword.ErrNotFound)
	}
}

func TestAskPassword(t *testing.T) {
	ctx := setup(t)
	name := account(t, ctx)

	keys(t, "a password\r", "another one\r", "\x03")
	if _, err := run(t, ctx, AddUser, "", name); !errors.Is(err, huh.ErrUserAborted) {
		t.Fatalf("passwords that differ: err = %v, want the form kept until aborted", err)
	}
	keys(t, "a password\r", "a password\r")
	if printed, err := run(t, ctx, AddUser, "", name); err != nil || printed != "Successfully created account "+name+"\n" {
		t.Fatalf("printed %q, err = %v; want the account created", printed, err)
	}
	if err := logIn(t, ctx, name, "a password"); err != nil {
		t.Errorf("log in: %v; want the password typed twice", err)
	}
}

// The accounts' commands: list, disable (log in refused, the list says so), enable, and revoke the sessions.
func TestManageAccounts(t *testing.T) {
	ctx := setup(t)
	name := account(t, ctx)
	if _, err := run(t, ctx, AddUser, "a password\n", name); err != nil {
		t.Fatal(err)
	}
	// The first account of a base is its admin, and the last active one cannot be disabled.
	if _, err := postgrey.GetDb().NewUpdate().Model((*domain.User)(nil)).Set("admin = false").Where("name = ?", name).Exec(ctx); err != nil {
		t.Fatal(err)
	}
	list := func(args ...string) string {
		t.Helper()
		command := &cobra.Command{}
		command.Flags().Bool("json", false, "")
		if err := command.ParseFlags(args); err != nil {
			t.Fatal(err)
		}
		command.SetContext(ctx)
		printed, err := run(t, ctx, func(_ *cobra.Command, args []string) error { return ListUsers(command, args) }, "")
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		return printed
	}

	if printed := list(); !strings.Contains(printed, name) || !strings.Contains(printed, "Active") {
		t.Errorf("list printed %q; want the account in a table", printed)
	}
	printed, err := run(t, ctx, DisableUser, "", name)
	if err != nil || !strings.HasPrefix(printed, "Successfully disabled "+name) {
		t.Fatalf("disable: printed %q, err = %v", printed, err)
	}
	if err := logIn(t, ctx, name, "a password"); !errors.Is(err, domain.ErrDisabled) {
		t.Errorf("log in once disabled: err = %v, want ErrDisabled", err)
	}
	if printed := list("--json"); !strings.Contains(printed, `"name": "`+name+`"`) || !strings.Contains(printed, `"disabled": true`) {
		t.Errorf("list --json printed %q; want the account disabled", printed)
	}

	if printed, err := run(t, ctx, EnableUser, "", name); err != nil || printed != "Successfully enabled "+name+"\n" {
		t.Fatalf("enable: printed %q, err = %v", printed, err)
	}
	if err := logIn(t, ctx, name, "a password"); err != nil {
		t.Fatalf("log in once enabled: %v", err)
	}
	printed, err = run(t, ctx, RevokeSessions, "", name)
	if err != nil || printed != "Successfully revoked 1 sessions and 0 tokens of "+name+"\n" {
		t.Errorf("revoke: printed %q, err = %v; want the session of the login", printed, err)
	}
	if _, err := run(t, ctx, DisableUser, "", "nobody-"+name); err == nil {
		t.Error("disable of an unknown account: no error")
	}
}

// Delete asks the name of the account: a wrong one or esc keeps it, the right one deletes it with its sessions; the last
// admin is refused before the name is asked.
func TestDeleteUser(t *testing.T) {
	ctx := setup(t)
	openSilo = func(context.Context) (silo.Store, error) { return silo.NewMemory(), nil }
	t.Cleanup(func() { openSilo = silo.New })
	admin, name := account(t, ctx), account(t, ctx)
	for _, each := range []string{admin, name} {
		if _, err := run(t, ctx, AddUser, "a password\n", each); err != nil {
			t.Fatal(err)
		}
	}
	db := postgrey.GetDb()
	// Exactly one admin: the first account of the base, whatever the other tests left.
	if _, err := db.NewUpdate().Model((*domain.User)(nil)).Set("admin = (name = ?)", admin).Where("true").Exec(ctx); err != nil {
		t.Fatal(err)
	}
	if err := logIn(t, ctx, name, "a password"); err != nil {
		t.Fatal(err)
	}
	exists := func(who string) bool {
		found, err := db.NewSelect().Model((*domain.User)(nil)).Where("name = ?", who).Exists(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return found
	}
	sessions := func() int64 {
		count, err := db.NewSelect().Model((*domain.Session)(nil)).Where("user_id IN (SELECT id FROM users WHERE name = ?)", name).Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return count
	}

	keys(t, "not the name\r", "\x03")
	if _, err := run(t, ctx, DeleteUser, "", name); !errors.Is(err, huh.ErrUserAborted) || !exists(name) {
		t.Errorf("a name not typed: err = %v, exists %v; want the account kept", err, exists(name))
	}
	if _, err := run(t, ctx, DeleteUser, "", "nobody-"+name); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown account: err = %v, want %v", err, ErrNotFound)
	}
	// Refused before the name is asked: no keys are given, a form would fail on them.
	if _, err := run(t, ctx, DeleteUser, "", admin); !errors.Is(err, deleteuser.ErrLastAdmin) || !exists(admin) {
		t.Errorf("the last admin: err = %v, exists %v; want it refused", err, exists(admin))
	}
	if sessions() != 1 {
		t.Fatalf("sessions = %d, want 1", sessions())
	}
	keys(t, name+"\r")
	printed, err := run(t, ctx, DeleteUser, "", strings.ToUpper(name))
	if err != nil || printed != "Successfully deleted account "+name+"\n" || exists(name) || sessions() != 0 {
		t.Errorf("printed %q, err = %v, exists %v, sessions %d; want the account and its sessions gone", printed, err, exists(name), sessions())
	}
}

// Purge asks the name of the account: a wrong one or esc keeps its notes, the right one empties it, the account and its
// sessions staying.
func TestPurgeUser(t *testing.T) {
	ctx := setup(t)
	name := account(t, ctx)
	if _, err := run(t, ctx, AddUser, "a password\n", name); err != nil {
		t.Fatal(err)
	}
	if err := logIn(t, ctx, name, "a password"); err != nil {
		t.Fatal(err)
	}
	var id string
	db := postgrey.GetDb()
	if err := db.NewSelect().Model((*domain.User)(nil)).Column("id").Where("name = ?", name).Scan(ctx, &id); err != nil {
		t.Fatal(err)
	}
	note := createnote.Process(domain.WithUser(ctx, id), db, createnote.Input{Content: "# A note to purge"})
	note.Run()
	if note.HasErr() {
		t.Fatal(note.GetErr())
	}
	count := func(model any) int64 {
		n, err := db.NewSelect().Model(model).Where("user_id = ?", id).Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}

	keys(t, "not the name\r", "\x03")
	if _, err := run(t, ctx, PurgeUser, "", name); !errors.Is(err, huh.ErrUserAborted) || count((*domain.Item)(nil)) != 1 {
		t.Errorf("a name not typed: err = %v, notes %d; want them kept", err, count((*domain.Item)(nil)))
	}
	if _, err := run(t, ctx, PurgeUser, "", "nobody-"+name); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown account: err = %v, want %v", err, ErrNotFound)
	}
	keys(t, name+"\r")
	printed, err := run(t, ctx, PurgeUser, "", strings.ToUpper(name))
	if err != nil || printed != "Successfully emptied account "+name+"\n" || count((*domain.Item)(nil)) != 0 || count((*domain.Session)(nil)) != 1 {
		t.Errorf("printed %q, err = %v, notes %d, sessions %d; want the notes gone, the account and its session kept", printed, err, count((*domain.Item)(nil)), count((*domain.Session)(nil)))
	}
}

func TestSetPlan(t *testing.T) {
	ctx := setup(t)
	name := account(t, ctx)
	if _, err := run(t, ctx, AddUser, "a password\n", name); err != nil {
		t.Fatal(err)
	}
	planOf := func() string {
		var plan string
		if err := postgrey.GetDb().NewSelect().Model((*domain.User)(nil)).Column("plan").Where("name = ?", name).Scan(ctx, &plan); err != nil {
			t.Fatal(err)
		}
		return plan
	}

	printed, err := run(t, ctx, SetPlan, "", strings.ToUpper(name), "ultra")
	if err != nil || printed != "Successfully changed the plan of "+strings.ToUpper(name)+" to ultra\n" || planOf() != "ultra" {
		t.Fatalf("printed %q, err = %v, plan %q; want ultra, the name found whatever its case", printed, err, planOf())
	}
	if _, err := run(t, ctx, SetPlan, "", name, "gold"); !errors.Is(err, edituser.ErrInvalidPlan) || planOf() != "ultra" {
		t.Errorf("unknown plan: err = %v, plan %q; want it refused and kept", err, planOf())
	}
	if _, err := run(t, ctx, SetPlan, "", "nobody-"+name, "base"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown account: err = %v, want %v", err, ErrNotFound)
	}
}

func TestRotateSecret(t *testing.T) {
	ctx := setup(t)
	t.Setenv(config.Env("OLD_SECRET"), "b2xkIHNlY3JldCBvZiB0aGUgc2VydmVyLCAzMiBieXQ=")

	printed, err := run(t, ctx, RotateSecret, "")
	if err != nil || !strings.HasPrefix(printed, "Successfully sealed ") {
		t.Errorf("printed %q, err = %v; want the keys sealed", printed, err)
	}

	// A key no secret opens stops the rotation.
	name := account(t, ctx)
	broken := domain.User{Name: name, PasswordHash: "-", DataKey: "bm90IGEga2V5"}
	if _, err := postgrey.GetDb().NewInsert().Model(&broken).Exec(ctx); err != nil {
		t.Fatal(err)
	}
	if printed, err := run(t, ctx, RotateSecret, ""); err == nil || printed != "" {
		t.Errorf("printed %q, err = %v; want the broken key to stop the rotation", printed, err)
	}
}

// clearSettings empties the one row before the test and after it, so each test starts on a server that has none.
func clearSettings(t *testing.T, ctx context.Context) {
	t.Helper()
	clear := func() {
		if _, err := postgrey.GetDb().NewDelete().Model((*domain.ServerSettings)(nil)).Where("true").Exec(ctx); err != nil {
			t.Errorf("clear the settings: %v", err)
		}
	}
	clear()
	t.Cleanup(clear)
}

func TestSettings(t *testing.T) {
	ctx := setup(t)
	clearSettings(t, ctx)

	defaults := "mcp_enabled: true\nweb_enabled: true\nadd_user_mode: invitation\ncli_token_lifetime: 90d\ninactive_accounts: never\n"
	if printed, err := run(t, ctx, Settings, ""); err != nil || printed != defaults {
		t.Fatalf("no row: printed %q, err = %v; want the defaults %q", printed, err, defaults)
	}
	if stored, _ := postgrey.GetDb().NewSelect().Model((*domain.ServerSettings)(nil)).Exists(ctx); stored {
		t.Error("showing the settings stored a row")
	}

	printed, err := run(t, ctx, SettingsSet, "", "mcp_enabled", "false")
	want := "mcp_enabled: false\nweb_enabled: true\nadd_user_mode: invitation\ncli_token_lifetime: 90d\ninactive_accounts: never\nSuccessfully changed the setting: a running server applies it now\n"
	if err != nil || printed != want {
		t.Fatalf("set: printed %q, err = %v; want %q", printed, err, want)
	}
	if _, err := run(t, ctx, SettingsSet, "", "add_user_mode", "public"); err != nil {
		t.Fatal(err)
	}
	shown := "mcp_enabled: false\nweb_enabled: true\nadd_user_mode: public\ncli_token_lifetime: 90d\ninactive_accounts: never\n"
	if printed, err := run(t, ctx, Settings, ""); err != nil || printed != shown {
		t.Errorf("after the sets: printed %q, err = %v; want %q", printed, err, shown)
	}
}

func TestSettingsSetRefusesInvalid(t *testing.T) {
	ctx := setup(t)
	clearSettings(t, ctx)

	for label, test := range map[string]struct {
		key, value string
		want       error
	}{
		"unknown key":        {"colour", "red", editserversettings.ErrUnknownKey},
		"not a bool":         {"mcp_enabled", "maybe", editserversettings.ErrInvalidBool},
		"unknown mode":       {"add_user_mode", "anyone", editserversettings.ErrInvalidAddUserMode},
		"unknown delay":      {"cli_token_lifetime", "2d", editserversettings.ErrInvalidLifetime},
		"unknown inactivity": {"inactive_accounts", "3d", editserversettings.ErrInvalidInactive},
	} {
		printed, err := run(t, ctx, SettingsSet, "", test.key, test.value)
		if !errors.Is(err, test.want) || printed != "" {
			t.Errorf("%s: printed %q, err = %v; want %v", label, printed, err, test.want)
		}
	}
	if stored, _ := postgrey.GetDb().NewSelect().Model((*domain.ServerSettings)(nil)).Exists(ctx); stored {
		t.Error("a refused value stored a row")
	}
}

// The command names the part as the admin types it; serve hears the order of restartserver.
func TestRestart(t *testing.T) {
	ctx := setup(t)
	heard := testlisten.Listen(t, ctx, postgrey.GetDb(), restartserver.Channel)

	for arg, want := range map[string]string{"api": restartserver.API, "mcp": restartserver.MCP} {
		printed, err := run(t, ctx, Restart, "", arg)
		if err != nil || !strings.HasPrefix(printed, "Asked serve to restart the "+strings.ToUpper(arg)) {
			t.Fatalf("restart %s: printed %q, err = %v", arg, printed, err)
		}
		select {
		case notification := <-heard:
			if notification.Payload != want {
				t.Fatalf("restart %s: heard %q, want %q", arg, notification.Payload, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("restart %s: nothing heard", arg)
		}
	}
}

// A batch says how many notes it touched; an untitled item shows a dash.
func TestActivityCells(t *testing.T) {
	at := time.Date(2026, 12, 2, 9, 5, 0, 0, time.Local)
	cells := activityCells([]listactivity.Row{
		{At: at, Account: "cyril", Kind: "import", Count: 12, Source: "mcp"},
		{At: at, Account: "cyril", Kind: "login", Source: "app"},
	}, "2006-01-02 15:04")
	want := [][]string{{"When", "Account", "Action", "Title", "From"},
		{"2026-12-02 09:05", "cyril", "import (12 notes)", "-", "mcp"},
		{"2026-12-02 09:05", "cyril", "login", "-", "app"}}
	if fmt.Sprint(cells) != fmt.Sprint(want) {
		t.Errorf("cells = %v, want %v", cells, want)
	}
}

// user list and the Accounts screen show the same columns in the same order: the screen's header is the command's, upper-cased.
func TestAccountColumnsAreShared(t *testing.T) {
	ctx := setup(t)
	account(t, ctx)
	command := &cobra.Command{}
	command.Flags().Bool("json", false, "")
	command.SetContext(ctx)
	printed, err := run(t, ctx, func(_ *cobra.Command, args []string) error { return ListUsers(command, args) }, "")
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Fields(ansi.Strip(strings.SplitN(printed, "\n", 2)[0]))
	want := accountColumns
	if len(got) < len(want) || !slices.Equal(got[:len(want)], want) {
		t.Errorf("user list header = %q, want it to start with %q", got, want)
	}
	screen := (&model{width: 200}).accountCells(nil)[0]
	for i, column := range accountColumns {
		if strings.TrimSpace(screen[i]) != strings.ToUpper(column) {
			t.Errorf("screen column %d = %q, want %q", i, screen[i], strings.ToUpper(column))
		}
	}
}

// user sessions lists the live sessions and tokens of an account, as a table or JSON, without the hash.
func TestSessionsCommand(t *testing.T) {
	ctx := setup(t)
	name := account(t, ctx)
	if _, err := run(t, ctx, AddUser, "a password\n", name); err != nil {
		t.Fatal(err)
	}
	command := &cobra.Command{}
	command.Flags().Bool("json", false, "")
	command.SetContext(ctx)
	sessions := func() (string, error) {
		return run(t, ctx, func(_ *cobra.Command, args []string) error { return Sessions(command, args) }, "", name)
	}

	if printed, err := sessions(); err != nil || printed != "No session or token\n" {
		t.Fatalf("no session: printed %q, err = %v", printed, err)
	}
	if err := logIn(t, ctx, name, "a password"); err != nil {
		t.Fatal(err)
	}
	printed, err := sessions()
	if err != nil || !strings.Contains(printed, "KIND") || !strings.Contains(printed, "session") || !strings.Contains(printed, "web") {
		t.Errorf("table: printed %q, err = %v; want the session", printed, err)
	}
	if err := command.Flags().Set("json", "true"); err != nil {
		t.Fatal(err)
	}
	printed, err = sessions()
	if err != nil || !strings.Contains(printed, `"kind": "session"`) || !strings.Contains(printed, `"client": "web"`) || strings.Contains(strings.ToLower(printed), "hash") {
		t.Errorf("--json: printed %q, err = %v; want the session without a hash", printed, err)
	}
	if _, err := run(t, ctx, func(_ *cobra.Command, args []string) error { return Sessions(command, args) }, "", "nobody-"+name); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown account: err = %v, want ErrNotFound", err)
	}
}
