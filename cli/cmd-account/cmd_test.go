package cmdaccount

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"charm.land/huh/v2"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/cyril-fl/tide/v2/config"
	"github.com/cyril-fl/tide/v2/core/api"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/huhform"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/adduser"
	"github.com/cyril-fl/tide/v2/core/services/process/approvedevicecode"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
	"github.com/cyril-fl/tide/v2/core/services/process/createsession"
	"github.com/cyril-fl/tide/v2/core/services/process/createtag"
	"github.com/cyril-fl/tide/v2/core/services/process/readsession"
	"github.com/cyril-fl/tide/v2/core/services/silo"
	"github.com/spf13/cobra"
)

func TestSameName(t *testing.T) {
	check := sameName("cyril")
	if err := check("cyril"); err != nil {
		t.Errorf("the name: %v", err)
	}
	for _, typed := range []string{"", "Cyril", "cyril ", "cyri"} {
		if check(typed) == nil {
			t.Errorf("%q confirmed the purge", typed)
		}
	}
}

// server is the URL of the API on the test base, for login and logout, clients of the API.
var server string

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
	http := httptest.NewServer(api.New(db, silo.NewMemory(), ""))
	server = http.URL
	t.Cleanup(func() {
		http.Close()
		postgrey.SetDb(previous)
		db.Close()
	})

	// The session file of the user, under HOME, stays untouched.
	t.Setenv("HOME", t.TempDir())
	t.Setenv(config.Env("URL"), "")
	t.Setenv(config.Env("SESSION"), "")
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
	command.Flags().Bool("json", false, "")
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

// addUser creates the account with the password "a password", as tide-server user add does.
func addUser(ctx context.Context, name string) (domain.User, error) {
	process := adduser.Process(ctx, postgrey.GetDb(), adduser.Input{Name: name, Password: "a password"})
	process.Run()
	return process.GetResult(), process.GetErr()
}

func logIn(t *testing.T, ctx context.Context, name, password string) error {
	t.Helper()
	process := createsession.Process(ctx, postgrey.GetDb(), createsession.Input{Name: name, Password: password})
	process.Run()
	return process.GetErr()
}

// loggedIn keeps a session of the account in the session file, as tide login does.
func loggedIn(t *testing.T, ctx context.Context, name string) string {
	t.Helper()
	session := createsession.Process(ctx, postgrey.GetDb(), createsession.Input{Name: name, Password: "a password"})
	session.Run()
	if session.HasErr() {
		t.Fatal(session.GetErr())
	}
	if err := (apiclient.Session{URL: server, Token: session.GetResult().Token}).Save(); err != nil {
		t.Fatal(err)
	}
	return session.GetResult().Token
}

// allowing stands for the account allowing, on the web app, the code of the link login opens.
func allowing(t *testing.T, ctx context.Context, user domain.User, allow bool) {
	t.Helper()
	before, unit := openBrowser, second
	second = time.Millisecond
	t.Cleanup(func() { openBrowser, second = before, unit })
	openBrowser = func(link string) {
		parsed, err := url.Parse(link)
		if err != nil || !strings.HasPrefix(link, server+"/device") {
			t.Errorf("link %q: %v; want the server's /device page", link, err)
			return
		}
		process := approvedevicecode.Process(domain.WithUser(ctx, user.ID), postgrey.GetDb(), approvedevicecode.Input{UserCode: parsed.Query().Get("code"), Allow: allow})
		process.Run()
		if process.HasErr() {
			t.Errorf("approve: %v", process.GetErr())
		}
	}
}

// Login keeps the server and the token of the CLI once the account allows the code; without a URL it logs in again
// to the saved server, without any it asks one; a refused code keeps no token.
func TestLogin(t *testing.T) {
	ctx := setup(t)
	name := account(t, ctx)
	user, err := addUser(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	file, err := apiclient.SessionFile()
	if err != nil {
		t.Fatal(err)
	}

	if _, err := run(t, ctx, Login, ""); !errors.Is(err, errNoServer) {
		t.Errorf("no url, no file: err = %v, want %v", err, errNoServer)
	}

	allowing(t, ctx, user, true)
	printed, err := run(t, ctx, Login, "", server)
	if err != nil || !strings.Contains(printed, "Your code: ") || !strings.HasSuffix(printed, "Logged in to "+server+"\n") {
		t.Fatalf("printed %q, err = %v; want the code then logged in", printed, err)
	}
	if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("session file: %v, %v; want it readable by the user only", info, err)
	}
	first := apiclient.Read()
	if first.URL != server || !strings.HasPrefix(first.Token, "tide_cli_") {
		t.Errorf("session = %+v, want the server and a CLI token", first)
	}
	if _, err := run(t, ctx, Whoami, ""); err != nil {
		t.Errorf("whoami with the CLI token: %v", err)
	}

	if _, err := run(t, ctx, Login, ""); err != nil {
		t.Fatalf("login without url: %v", err)
	}
	if again := apiclient.Read(); again.URL != server || again.Token == first.Token || again.Token == "" {
		t.Errorf("session = %+v, want the saved server and a new token", again)
	}

	allowing(t, ctx, user, false)
	kept, _ := os.ReadFile(file)
	if _, err := run(t, ctx, Login, ""); !errors.Is(err, errDenied) {
		t.Errorf("refused: err = %v, want %v", err, errDenied)
	}
	if now, _ := os.ReadFile(file); string(now) != string(kept) {
		t.Errorf("session file rewritten by a refused login")
	}
}

// poll waits while pending, adds 5 seconds after slow_down, and stops at a token, a refusal or an expired code.
func TestPoll(t *testing.T) {
	before := second
	second = time.Millisecond
	t.Cleanup(func() { second = before })
	for _, test := range []struct {
		answers []string
		err     error
	}{
		{[]string{"authorization_pending", "slow_down", ""}, nil},
		{[]string{"authorization_pending", "access_denied"}, errDenied},
		{[]string{"expired_token"}, errExpired},
	} {
		var polls []time.Time
		fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			answer := test.answers[len(polls)]
			polls = append(polls, time.Now())
			w.Header().Set("Content-Type", "application/json")
			if answer == "" {
				fmt.Fprint(w, `{"token":"tide_cli_x"}`)
				return
			}
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprintf(w, `{"error":%q}`, answer)
		}))
		client, err := apiclient.New(fake.URL)
		if err != nil {
			t.Fatal(err)
		}
		token, err := poll(context.Background(), client, "code", second)
		fake.Close()
		if !errors.Is(err, test.err) || len(polls) != len(test.answers) || (err == nil && token != "tide_cli_x") {
			t.Errorf("%v: token %q, err = %v after %d polls", test.answers, token, err, len(polls))
		}
		if test.err == nil && polls[2].Sub(polls[1]) < 6*second {
			t.Errorf("poll after slow_down came after %s, want 6 intervals", polls[2].Sub(polls[1]))
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := poll(ctx, nil, "code", time.Hour); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled: err = %v, want context.Canceled", err)
	}
}

// whoami needs a session, then prints its account and server; an expired one gives the API's message.
func TestWhoami(t *testing.T) {
	ctx := setup(t)
	if _, err := run(t, ctx, Whoami, ""); !errors.Is(err, apiclient.ErrNoSession) {
		t.Errorf("no session: err = %v, want %v", err, apiclient.ErrNoSession)
	}

	name := account(t, ctx)
	if _, err := addUser(ctx, name); err != nil {
		t.Fatal(err)
	}
	loggedIn(t, ctx, name)
	printed, err := run(t, ctx, Whoami, "")
	if want := name + " on " + server + "\n"; err != nil || printed != want {
		t.Errorf("printed %q, err = %v; want %q", printed, err, want)
	}
	asJSON := func(command *cobra.Command, args []string) error {
		command.Flags().Set("json", "true")
		return Whoami(command, args)
	}
	printed, err = run(t, ctx, asJSON, "")
	if err != nil || !strings.Contains(printed, `"name": "`+name+`"`) || !strings.Contains(printed, `"server": "`+server+`"`) {
		t.Errorf("--json: printed %s, err = %v; want the account and its server", printed, err)
	}

	// A refused TIDE_SESSION gives the API's message and leaves the file alone.
	t.Setenv(config.Env("SESSION"), "expired")
	if _, err := run(t, ctx, Whoami, ""); err == nil || err.Error() != readsession.ErrNoSession.Error() {
		t.Errorf("unknown token: err = %v, want %v", err, readsession.ErrNoSession)
	}
	t.Setenv(config.Env("SESSION"), "")
	if apiclient.Read().Token == "" {
		t.Errorf("the file's token went with TIDE_SESSION's 401")
	}

	// A refused token of the file goes from it, its server stays.
	if err := (apiclient.Session{URL: server, Token: "revoked"}).Save(); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, ctx, Whoami, ""); !errors.Is(err, apiclient.ErrExpired) {
		t.Errorf("revoked token: err = %v, want %v", err, apiclient.ErrExpired)
	}
	if session := apiclient.Read(); session.URL != server || session.Token != "" {
		t.Errorf("session after a 401 = %+v, want the server without token", session)
	}
	if _, err := run(t, ctx, Whoami, ""); !errors.Is(err, apiclient.ErrNoSession) {
		t.Errorf("after a 401: err = %v, want %v", err, apiclient.ErrNoSession)
	}
}

// The purge asks the account's name: a wrong one empties nothing, the right one every tag (and note, folder, image).
func TestPurge(t *testing.T) {
	ctx := setup(t)
	name := account(t, ctx)
	if _, err := addUser(ctx, name); err != nil {
		t.Fatal(err)
	}
	loggedIn(t, ctx, name)
	ctx, err := withAccount(ctx)
	if err != nil {
		t.Fatal(err)
	}
	tag := createtag.Process(ctx, postgrey.GetDb(), []string{"kept"})
	tag.Run()
	if tag.HasErr() {
		t.Fatal(tag.GetErr())
	}
	tags := func() int64 {
		count, err := postgrey.GetDb().NewSelect().Model((*domain.Tag)(nil)).Where("user_id = ?", domain.UserID(ctx)).Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return count
	}

	keys(t, "not "+name+"\r", "\x03")
	if _, err := run(t, ctx, Purge, ""); !errors.Is(err, huh.ErrUserAborted) || tags() != 1 {
		t.Fatalf("wrong name: err = %v, %d tags; want the form kept until aborted and the tag kept", err, tags())
	}
	keys(t, name+"\r")
	printed, err := run(t, ctx, Purge, "")
	if err != nil || printed != "Successfully emptied account "+name+"\n" || tags() != 0 {
		t.Errorf("printed %q, err = %v, %d tags; want the account emptied", printed, err, tags())
	}
}

// Logged out, the commands acting for an account refuse; logged in, they act for its user; logout ends both.
func TestSession(t *testing.T) {
	ctx := setup(t)

	if _, err := withAccount(ctx); !errors.Is(err, readsession.ErrNoSession) {
		t.Errorf("no session: err = %v, want %v", err, readsession.ErrNoSession)
	}
	if _, err := run(t, ctx, Purge, ""); !errors.Is(err, apiclient.ErrNoSession) {
		t.Errorf("purge with no session: err = %v, want %v", err, apiclient.ErrNoSession)
	}

	name := account(t, ctx)
	if _, err := addUser(ctx, name); err != nil {
		t.Fatal(err)
	}
	token := loggedIn(t, ctx, name)
	if _, err := withAccount(ctx); err != nil {
		t.Fatalf("act for the account: %v", err)
	}

	printed, err := run(t, ctx, Logout, "")
	if err != nil || printed != "Logged out\n" {
		t.Fatalf("printed %q, err = %v; want logged out", printed, err)
	}
	if session := apiclient.Read(); session.URL != server || session.Token != "" {
		t.Errorf("session after logout = %+v, want the server kept without token", session)
	}
	check := readsession.Process(ctx, postgrey.GetDb(), token)
	check.Run()
	if !errors.Is(check.GetErr(), readsession.ErrNoSession) {
		t.Errorf("session in the base: err = %v, want it deleted", check.GetErr())
	}
}

// withAccount acts for the account of the CLI's session, as the API does for the token the CLI sends it.
func withAccount(ctx context.Context) (context.Context, error) {
	session := readsession.Process(ctx, postgrey.GetDb(), apiclient.Read().Token)
	session.Run()
	if session.HasErr() {
		return ctx, session.GetErr()
	}
	return domain.WithUser(ctx, session.GetResult().ID), nil
}
