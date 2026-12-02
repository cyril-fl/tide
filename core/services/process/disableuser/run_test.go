package disableuser

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/adduser"
	"github.com/cyril-fl/tide/v2/core/services/process/createapitoken"
	"github.com/cyril-fl/tide/v2/core/services/process/createoauthtoken"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
	"github.com/cyril-fl/tide/v2/core/services/process/createsession"
	"github.com/cyril-fl/tide/v2/core/services/process/enableuser"
	"github.com/cyril-fl/tide/v2/core/services/process/readapitoken"
	"github.com/cyril-fl/tide/v2/core/services/process/readsession"
	"github.com/cyril-fl/tide/v2/core/services/process/refreshoauthtoken"
	"github.com/cyril-fl/tide/v2/core/services/secret"
	"github.com/cyril-fl/tide/v2/core/services/testaccount"
	"github.com/uptrace/bun"
)

const pass = "a-good-password"

// A disabled account is refused at every door, its data kept, and works again once enabled.
func TestDisabledAccountIsRefused(t *testing.T) {
	ctx, tx := base(t)
	admin := add(t, ctx, tx, "admin")
	user := add(t, ctx, tx, "user")
	onlyAdmins(t, ctx, tx, admin.ID)

	// A session, an API token and an OAuth connection made while it was enabled.
	login := createsession.Process(ctx, tx, createsession.Input{Name: user.Name, Password: pass})
	login.Run()
	if login.HasErr() {
		t.Fatalf("login: %v", login.GetErr())
	}
	userCtx := domain.WithUser(ctx, user.ID)
	if err := secret.Load(ctx, tx, user.ID); err != nil {
		t.Fatal(err)
	}
	apiToken := createapitoken.Process(userCtx, tx, createapitoken.Input{Name: "script"})
	apiToken.Run()
	if apiToken.HasErr() {
		t.Fatalf("api token: %v", apiToken.GetErr())
	}
	oauth, row := createoauthtoken.NewTokens()
	row.UserID, row.OAuth, row.ClientID = user.ID, true, "client-a"
	var err error
	if row.Name, err = secret.Seal(user.ID, "client"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.NewInsert().Model(&row).Exec(ctx); err != nil {
		t.Fatal(err)
	}

	disable := Process(ctx, tx, user.Name)
	disable.Run()
	if disable.HasErr() {
		t.Fatalf("disable: %v", disable.GetErr())
	}

	// Disabling again does nothing.
	again := Process(ctx, tx, user.Name)
	again.Run()
	if again.HasErr() {
		t.Errorf("disable twice: %v", again.GetErr())
	}

	wrong := createsession.Process(ctx, tx, createsession.Input{Name: user.Name, Password: "wrong password"})
	wrong.Run()
	if !errors.Is(wrong.GetErr(), createsession.ErrBadCredentials) {
		t.Errorf("wrong password: err = %v, want ErrBadCredentials", wrong.GetErr())
	}
	refused := createsession.Process(ctx, tx, createsession.Input{Name: user.Name, Password: pass})
	refused.Run()
	if !errors.Is(refused.GetErr(), domain.ErrDisabled) {
		t.Errorf("login: err = %v, want ErrDisabled", refused.GetErr())
	}
	session := readsession.Process(ctx, tx, login.GetResult().Token)
	session.Run()
	if !errors.Is(session.GetErr(), domain.ErrDisabled) {
		t.Errorf("existing session: err = %v, want ErrDisabled", session.GetErr())
	}
	token := readapitoken.Process(ctx, tx, apiToken.GetResult().Token)
	token.Run()
	if !errors.Is(token.GetErr(), domain.ErrDisabled) {
		t.Errorf("existing API token: err = %v, want ErrDisabled", token.GetErr())
	}
	oauthToken := readapitoken.Process(ctx, tx, oauth.AccessToken)
	oauthToken.Run()
	if !errors.Is(oauthToken.GetErr(), domain.ErrDisabled) {
		t.Errorf("OAuth access token: err = %v, want ErrDisabled", oauthToken.GetErr())
	}
	refresh := refreshoauthtoken.Process(ctx, tx, refreshoauthtoken.Input{RefreshToken: oauth.RefreshToken, ClientID: "client-a"})
	refresh.Run()
	if !errors.Is(refresh.GetErr(), createoauthtoken.ErrInvalidGrant) {
		t.Errorf("OAuth refresh: err = %v, want ErrInvalidGrant", refresh.GetErr())
	}
	if err := domain.EnsureEnabled(ctx, tx, user.ID); !errors.Is(err, domain.ErrDisabled) {
		t.Errorf("EnsureEnabled: err = %v, want ErrDisabled", err)
	}

	// Enabled again: the session, the token and a new login work, nothing was deleted.
	enable := enableuser.Process(ctx, tx, user.Name)
	enable.Run()
	if enable.HasErr() {
		t.Fatalf("enable: %v", enable.GetErr())
	}
	for name, process := range map[string]interface {
		Run()
		HasErr() bool
	}{
		"login":     createsession.Process(ctx, tx, createsession.Input{Name: user.Name, Password: pass}),
		"session":   readsession.Process(ctx, tx, login.GetResult().Token),
		"API token": readapitoken.Process(ctx, tx, apiToken.GetResult().Token),
		"OAuth":     refreshoauthtoken.Process(ctx, tx, refreshoauthtoken.Input{RefreshToken: oauth.RefreshToken, ClientID: "client-a"}),
	} {
		process.Run()
		if process.HasErr() {
			t.Errorf("%s after enable: refused", name)
		}
	}

	missing := Process(ctx, tx, "nobody-"+t.Name())
	missing.Run()
	if !errors.Is(missing.GetErr(), ErrNotFound) {
		t.Errorf("unknown account: err = %v, want ErrNotFound", missing.GetErr())
	}
	absent := enableuser.Process(ctx, tx, "nobody-"+t.Name())
	absent.Run()
	if !errors.Is(absent.GetErr(), enableuser.ErrNotFound) {
		t.Errorf("enable unknown account: err = %v, want ErrNotFound", absent.GetErr())
	}
}

// The last active admin cannot be disabled: a disabled admin does not count, and enabling one gives the choice back.
func TestLastActiveAdminIsKept(t *testing.T) {
	ctx, tx := base(t)
	first := add(t, ctx, tx, "first")
	second := add(t, ctx, tx, "second")
	onlyAdmins(t, ctx, tx, first.ID, second.ID)

	steps := []struct {
		name    string
		disable string
		want    error
	}{
		{"one of two admins", first.Name, nil},
		{"the last active one", second.Name, ErrLastAdmin},
		{"a disabled admin again", first.Name, nil},
	}
	for _, step := range steps {
		process := Process(ctx, tx, step.disable)
		process.Run()
		if !errors.Is(process.GetErr(), step.want) {
			t.Errorf("%s: err = %v, want %v", step.name, process.GetErr(), step.want)
		}
	}

	enable := enableuser.Process(ctx, tx, first.Name)
	enable.Run()
	process := Process(ctx, tx, second.Name)
	process.Run()
	if process.HasErr() {
		t.Errorf("second admin once the first is back: %v", process.GetErr())
	}
}

// connected is the base of the package: one connection and one schema for every test, the schema taking locks
// that a second run would wait for.
var connected = sync.OnceValue(func() *bun.DB {
	env := postgrey.NewEnvironment()
	env.ReadEnv()
	db := env.Connect()
	schema := createschema.Process(context.Background(), db)
	schema.Run()
	if schema.HasErr() {
		panic(schema.GetErr())
	}
	return db
})

// base gives a transaction rolled back at the end, with an account in ctx.
func base(t *testing.T) (context.Context, bun.Tx) {
	t.Helper()
	ctx := context.Background()
	tx, err := connected().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tx.Rollback() })
	ctx, tx = testaccount.New(t, ctx, tx)
	return ctx, tx
}

func add(t *testing.T, ctx context.Context, tx bun.Tx, name string) domain.User {
	t.Helper()
	process := adduser.Process(ctx, tx, adduser.Input{Name: name + "-" + t.Name(), Password: pass})
	process.Run()
	if process.HasErr() {
		t.Fatalf("add %s: %v", name, process.GetErr())
	}
	return process.GetResult()
}

// onlyAdmins makes the accounts of ids the admins of the base, whoever was one before.
func onlyAdmins(t *testing.T, ctx context.Context, tx bun.Tx, ids ...string) {
	t.Helper()
	if _, err := tx.NewUpdate().Model((*domain.User)(nil)).Set("admin = (id IN (?))", bun.In(ids)).Where("TRUE").Exec(ctx); err != nil {
		t.Fatal(err)
	}
}
