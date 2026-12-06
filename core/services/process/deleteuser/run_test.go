package deleteuser

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/adduser"
	"github.com/cyril-fl/tide/v2/core/services/process/createapitoken"
	"github.com/cyril-fl/tide/v2/core/services/process/createnote"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
	"github.com/cyril-fl/tide/v2/core/services/process/editpassword"
	"github.com/cyril-fl/tide/v2/core/services/secret"
	"github.com/cyril-fl/tide/v2/core/services/silo"
	"github.com/cyril-fl/tide/v2/core/services/testaccount"
	"github.com/uptrace/bun"
)

func TestDeleteUser(t *testing.T) {
	ctx, tx := base(t)
	store := silo.NewMemory()

	// The account to delete, with an image of its own.
	victim := add(t, ctx, tx, "victim")
	// No name: it is sealed by the key of its account, which this test never loads.
	file := domain.File{UserID: victim.ID, ContentType: "image/png", Size: 3}
	if _, err := tx.NewInsert().Model(&file).Returning("id").Exec(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.Put(ctx, file.Key(), []byte("png"), file.ContentType); err != nil {
		t.Fatal(err)
	}
	// Sealed snippets and saved searches, then its key forgotten as after a restart: the delete must not read them.
	if err := secret.Load(ctx, tx, victim.ID); err != nil {
		t.Fatal(err)
	}
	snippets, err := domain.Snippets{{Name: "sig", Content: "victim"}}.Seal(victim.ID)
	if err != nil {
		t.Fatal(err)
	}
	searches, err := domain.SavedSearches{{ID: "s1", Name: "Go"}}.Seal(victim.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.NewUpdate().Model((*domain.User)(nil)).Set("snippets = ?", snippets).Set("saved_searches = ?", searches).Where("id = ?", victim.ID).Exec(ctx); err != nil {
		t.Fatal(err)
	}
	secret.Forget(victim.ID)

	process := Process(ctx, tx, store, victim.ID)
	process.Run()
	if process.HasErr() {
		t.Fatalf("delete: %v", process.GetErr())
	}

	gone, err := tx.NewSelect().Model((*domain.User)(nil)).Where("id = ?", victim.ID).Exists(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if gone {
		t.Error("the account is still there")
	}
	if _, left := store.Objects[file.Key()]; left {
		t.Error("the bytes of its image are still in the store")
	}
}

func TestDeleteUserRefusals(t *testing.T) {
	ctx, tx := base(t)
	store := silo.NewMemory()

	process := Process(ctx, tx, store, "3f2a4b1c-0d9e-4a8b-9c7d-1e2f3a4b5c6d")
	process.Run()
	if !errors.Is(process.GetErr(), ErrNotFound) {
		t.Errorf("an unknown id: err = %v, want ErrNotFound", process.GetErr())
	}

	// The last admin: nobody could create an account any more.
	admin := add(t, ctx, tx, "admin")
	if _, err := tx.NewUpdate().Model((*domain.User)(nil)).Set("admin = (id = ?)", admin.ID).Where("TRUE").Exec(ctx); err != nil {
		t.Fatal(err)
	}
	process = Process(ctx, tx, store, admin.ID)
	process.Run()
	if !errors.Is(process.GetErr(), ErrLastAdmin) {
		t.Errorf("the last admin: err = %v, want ErrLastAdmin", process.GetErr())
	}
}

// An account deletes itself with its password: no row of it is left in any table that has a user_id, a table added
// later included.
func TestDeleteSelf(t *testing.T) {
	ctx, tx := base(t)
	store := silo.NewMemory()
	user := add(t, ctx, tx, "self")
	ctx = domain.WithUser(ctx, user.ID)
	if err := secret.Load(ctx, tx, user.ID); err != nil {
		t.Fatal(err)
	}
	note := createnote.Process(ctx, tx, createnote.Input{Content: "# Mine"})
	note.Run()
	token := createapitoken.Process(ctx, tx, createapitoken.Input{Name: "script"})
	token.Run()
	session := domain.Session{UserID: user.ID, TokenHash: "hash-" + t.Name(), ExpiresAt: time.Now().Add(time.Hour)}
	if _, err := tx.NewInsert().Model(&session).Exec(ctx); err != nil || note.HasErr() || token.HasErr() {
		t.Fatalf("fixtures: %v, %v, %v", err, note.GetErr(), token.GetErr())
	}

	process := Self(ctx, tx, store, "wrong")
	process.Run()
	if !errors.Is(process.GetErr(), editpassword.ErrWrongPassword) {
		t.Fatalf("a wrong password: err = %v, want ErrWrongPassword", process.GetErr())
	}
	process = Self(ctx, tx, store, "a-good-password")
	process.Run()
	if process.HasErr() {
		t.Fatalf("delete self: %v", process.GetErr())
	}

	var tables []string
	if err := tx.NewRaw("SELECT table_name FROM information_schema.columns WHERE column_name = 'user_id' AND table_schema = current_schema()").Scan(ctx, &tables); err != nil || len(tables) < 5 {
		t.Fatalf("tables with a user_id: %v, %v", tables, err)
	}
	for _, table := range tables {
		left, err := tx.NewSelect().Table(table).Where("user_id = ?", user.ID).Count(ctx)
		if err != nil || left > 0 {
			t.Errorf("%s: %d rows of the deleted account left, %v: its FK needs ON DELETE CASCADE", table, left, err)
		}
	}
	if left, err := tx.NewSelect().Table("note_versions").Where("item_id = ?", note.GetResult().ID).Count(ctx); err != nil || left > 0 {
		t.Errorf("note_versions: %d left, %v", left, err)
	}

	// The last admin cannot leave, password or not.
	admin := add(t, ctx, tx, "admin")
	if _, err := tx.NewUpdate().Model((*domain.User)(nil)).Set("admin = (id = ?)", admin.ID).Where("TRUE").Exec(ctx); err != nil {
		t.Fatal(err)
	}
	process = Self(domain.WithUser(ctx, admin.ID), tx, store, "a-good-password")
	process.Run()
	if !errors.Is(process.GetErr(), ErrLastAdmin) {
		t.Errorf("the last admin: err = %v, want ErrLastAdmin", process.GetErr())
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
	db := connected()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tx.Rollback() })
	ctx, tx = testaccount.New(t, ctx, tx)
	return ctx, tx
}

func add(t *testing.T, ctx context.Context, tx bun.Tx, name string) domain.User {
	t.Helper()
	process := adduser.Process(ctx, tx, adduser.Input{Name: name + "-" + t.Name(), Password: "a-good-password"})
	process.Run()
	if process.HasErr() {
		t.Fatalf("add %s: %v", name, process.GetErr())
	}
	return process.GetResult()
}
