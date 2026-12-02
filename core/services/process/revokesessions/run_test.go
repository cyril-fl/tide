package revokesessions

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/adduser"
	"github.com/cyril-fl/tide/v2/core/services/process/createapitoken"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
	"github.com/cyril-fl/tide/v2/core/services/process/createsession"
	"github.com/cyril-fl/tide/v2/core/services/process/readapitoken"
	"github.com/cyril-fl/tide/v2/core/services/process/readsession"
	"github.com/cyril-fl/tide/v2/core/services/secret"
	"github.com/cyril-fl/tide/v2/core/services/testaccount"
	"github.com/uptrace/bun"
)

// Revoking logs one account out of every device, sessions and tokens, and leaves the others' alone.
func TestRevokeSessionsTouchesOnlyThatAccount(t *testing.T) {
	ctx, tx := base(t)
	victim := signedIn(t, ctx, tx, "victim")
	other := signedIn(t, ctx, tx, "other")

	process := Process(ctx, tx, victim.name)
	process.Run()
	if process.HasErr() {
		t.Fatalf("revoke: %v", process.GetErr())
	}
	if got := process.GetResult(); got != (Result{Sessions: 1, Tokens: 1}) {
		t.Errorf("result = %+v, want 1 session and 1 token", got)
	}

	session := readsession.Process(ctx, tx, victim.session)
	session.Run()
	if !errors.Is(session.GetErr(), readsession.ErrNoSession) {
		t.Errorf("revoked session: err = %v, want ErrNoSession", session.GetErr())
	}
	token := readapitoken.Process(ctx, tx, victim.token)
	token.Run()
	if !errors.Is(token.GetErr(), readsession.ErrNoSession) {
		t.Errorf("revoked token: err = %v, want ErrNoSession", token.GetErr())
	}

	session = readsession.Process(ctx, tx, other.session)
	session.Run()
	if session.HasErr() {
		t.Errorf("the other account's session: %v", session.GetErr())
	}
	token = readapitoken.Process(ctx, tx, other.token)
	token.Run()
	if token.HasErr() {
		t.Errorf("the other account's token: %v", token.GetErr())
	}

	missing := Process(ctx, tx, "nobody-"+t.Name())
	missing.Run()
	if !errors.Is(missing.GetErr(), ErrNotFound) {
		t.Errorf("unknown account: err = %v, want ErrNotFound", missing.GetErr())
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

type device struct{ name, session, token string }

// signedIn makes an account with a session and an API token.
func signedIn(t *testing.T, ctx context.Context, tx bun.Tx, name string) device {
	t.Helper()
	added := adduser.Process(ctx, tx, adduser.Input{Name: name + "-" + t.Name(), Password: "a-good-password"})
	added.Run()
	if added.HasErr() {
		t.Fatalf("add %s: %v", name, added.GetErr())
	}
	user := added.GetResult()
	login := createsession.Process(ctx, tx, createsession.Input{Name: user.Name, Password: "a-good-password"})
	login.Run()
	if login.HasErr() {
		t.Fatalf("login %s: %v", name, login.GetErr())
	}
	if err := secret.Load(ctx, tx, user.ID); err != nil {
		t.Fatal(err)
	}
	api := createapitoken.Process(domain.WithUser(ctx, user.ID), tx, createapitoken.Input{Name: "script"})
	api.Run()
	if api.HasErr() {
		t.Fatalf("token %s: %v", name, api.GetErr())
	}
	return device{user.Name, login.GetResult().Token, api.GetResult().Token}
}
