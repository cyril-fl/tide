package revokesession

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
	"github.com/cyril-fl/tide/v2/core/services/testaccount"
	"github.com/uptrace/bun"
)

// One session goes by its id; one of another account is not found and stays.
func TestRevokeSession(t *testing.T) {
	ctx := context.Background()
	tx, err := connected().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tx.Rollback() })
	ctx, tx = testaccount.New(t, ctx, tx)
	other, tx := testaccount.New(t, ctx, tx)

	mine := domain.Session{UserID: domain.UserID(ctx), TokenHash: "mine-" + t.Name(), ExpiresAt: time.Now().Add(time.Hour)}
	theirs := domain.Session{UserID: domain.UserID(other), TokenHash: "theirs-" + t.Name(), ExpiresAt: time.Now().Add(time.Hour)}
	for _, session := range []*domain.Session{&mine, &theirs} {
		if _, err := tx.NewInsert().Model(session).Returning("id").Exec(ctx); err != nil {
			t.Fatal(err)
		}
	}

	process := Process(ctx, tx, theirs.ID)
	process.Run()
	if !errors.Is(process.GetErr(), ErrNotFound) {
		t.Errorf("session of another account: err = %v, want ErrNotFound", process.GetErr())
	}
	process = Process(ctx, tx, mine.ID)
	process.Run()
	if process.HasErr() {
		t.Fatalf("revoke: %v", process.GetErr())
	}
	if n, _ := tx.NewSelect().Model((*domain.Session)(nil)).Where("id IN (?)", bun.In([]string{mine.ID, theirs.ID})).Count(ctx); n != 1 {
		t.Errorf("%d sessions left, want only the other account's", n)
	}
}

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
