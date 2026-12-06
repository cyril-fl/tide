package createsession_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/adduser"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
	"github.com/cyril-fl/tide/v2/core/services/process/createsession"
	"github.com/cyril-fl/tide/v2/core/services/process/deletesession"
	"github.com/cyril-fl/tide/v2/core/services/process/readsession"
	"github.com/cyril-fl/tide/v2/core/services/process/resetpassword"
	"github.com/cyril-fl/tide/v2/core/services/secret"
)

// An account from its creation to a new password: log in, find the session, log out.
func TestAccountLifecycle(t *testing.T) {
	ctx := context.Background()
	env := postgrey.NewEnvironment()
	env.ReadEnv()
	db := env.Connect()
	defer db.Close()

	schema := createschema.Process(ctx, db)
	schema.Run()
	if schema.HasErr() {
		t.Fatalf("create schema: %v", schema.GetErr())
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	// run runs a process and gives its error.
	run := func(process interface {
		Run()
		GetErr() error
	}) error {
		process.Run()
		return process.GetErr()
	}

	name := fmt.Sprintf("Account-%d", time.Now().UnixNano())
	add := adduser.Process(ctx, tx, adduser.Input{Name: name, Password: "correct horse"})
	add.Run()
	if add.HasErr() {
		t.Fatalf("add: %v", add.GetErr())
	}
	for input, want := range map[adduser.Input]error{
		{Name: name, Password: "correct horse"}: adduser.ErrNameTaken,
		{Name: " ", Password: "correct horse"}:  adduser.ErrNoName,
		{Name: name + "x", Password: "short"}:   adduser.ErrShortPassword,
	} {
		if err := run(adduser.Process(ctx, tx, input)); !errors.Is(err, want) {
			t.Errorf("add %+v: err = %v, want %v", input, err, want)
		}
	}

	for _, wrong := range []createsession.Input{{Name: name, Password: "wrong horse"}, {Name: "nobody-" + name, Password: "correct horse"}} {
		if err := run(createsession.Process(ctx, tx, wrong)); !errors.Is(err, createsession.ErrBadCredentials) {
			t.Errorf("login %q: err = %v, want %v", wrong.Name, err, createsession.ErrBadCredentials)
		}
	}
	// The name is found whatever its case.
	login := createsession.Process(ctx, tx, createsession.Input{Name: " account-" + name[8:], Password: "correct horse"})
	login.Run()
	if login.HasErr() || login.GetResult().Token == "" {
		t.Fatalf("login: %v", login.GetErr())
	}
	token := login.GetResult().Token

	read := readsession.Process(ctx, tx, token)
	read.Run()
	if read.HasErr() || read.GetResult().ID != add.GetResult().ID {
		t.Fatalf("session = %+v, %v; want the account", read.GetResult(), read.GetErr())
	}

	// A new password logs every device out.
	reset := resetpassword.Process(ctx, tx, name, "battery staple")
	reset.Run()
	if reset.HasErr() {
		t.Fatalf("reset: %v", reset.GetErr())
	}
	if err := run(readsession.Process(ctx, tx, token)); !errors.Is(err, readsession.ErrNoSession) {
		t.Errorf("session after reset: err = %v, want %v", err, readsession.ErrNoSession)
	}
	if err := run(createsession.Process(ctx, tx, createsession.Input{Name: name, Password: "correct horse"})); !errors.Is(err, createsession.ErrBadCredentials) {
		t.Errorf("login with the old password: err = %v, want %v", err, createsession.ErrBadCredentials)
	}
	for input, want := range map[[2]string]error{
		{name, "short"}:                      adduser.ErrShortPassword,
		{"nobody-" + name, "battery staple"}: resetpassword.ErrNotFound,
	} {
		if err := run(resetpassword.Process(ctx, tx, input[0], input[1])); !errors.Is(err, want) {
			t.Errorf("reset %q: err = %v, want %v", input[0], err, want)
		}
	}
	again := createsession.Process(ctx, tx, createsession.Input{Name: name, Password: "battery staple"})
	again.Run()
	if again.HasErr() {
		t.Fatalf("login with the new password: %v", again.GetErr())
	}

	if err := run(deletesession.Process(ctx, tx, again.GetResult().Token)); err != nil {
		t.Fatalf("logout: %v", err)
	}
	if err := run(readsession.Process(ctx, tx, again.GetResult().Token)); !errors.Is(err, readsession.ErrNoSession) {
		t.Errorf("session after logout: err = %v, want %v", err, readsession.ErrNoSession)
	}
}

// After a restart no key is in memory: the login reads the sealed columns of users only once it loaded the key.
func TestLoginBeforeKeyLoaded(t *testing.T) {
	ctx := context.Background()
	env := postgrey.NewEnvironment()
	env.ReadEnv()
	db := env.Connect()
	defer db.Close()

	schema := createschema.Process(ctx, db)
	schema.Run()
	if schema.HasErr() {
		t.Fatalf("create schema: %v", schema.GetErr())
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	name := fmt.Sprintf("Restart-%d", time.Now().UnixNano())
	add := adduser.Process(ctx, tx, adduser.Input{Name: name, Password: "correct horse"})
	add.Run()
	if add.HasErr() {
		t.Fatalf("add: %v", add.GetErr())
	}
	userID := add.GetResult().ID
	if err := secret.Load(ctx, tx, userID); err != nil {
		t.Fatal(err)
	}
	snippets, err := domain.Snippets{{Name: "sig", Content: "Cyril"}}.Seal(userID)
	if err != nil {
		t.Fatal(err)
	}
	searches, err := domain.SavedSearches{{ID: "s1", Name: "Go"}}.Seal(userID)
	if err != nil {
		t.Fatal(err)
	}
	skills, err := domain.Skills{{Name: "index", Description: "d", Content: "c"}}.Seal(userID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.NewUpdate().Model((*domain.User)(nil)).Set("snippets = ?", snippets).Set("skills = ?", skills).Set("plan = ?", "ultra").Set("saved_searches = ?", searches).Where("id = ?", userID).Exec(ctx); err != nil {
		t.Fatal(err)
	}
	secret.Forget(userID)

	login := createsession.Process(ctx, tx, createsession.Input{Name: name, Password: "correct horse"})
	login.Run()
	if login.HasErr() {
		t.Fatalf("login: %v", login.GetErr())
	}
	user := login.GetResult().User
	if len(user.Snippets) != 1 || user.Snippets[0].Content != "Cyril" || len(user.SavedSearches) != 1 || user.SavedSearches[0].Name != "Go" || len(user.Skills) != 1 || user.Skills[0].Content != "c" {
		t.Errorf("login = %+v, %+v, %+v; want the snippets, saved searches and skills in clear", user.Snippets, user.SavedSearches, user.Skills)
	}
}
