package readapitoken_test

import (
	"context"
	"testing"
	"time"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/createapitoken"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
	"github.com/cyril-fl/tide/v2/core/services/process/readapitoken"
	"github.com/cyril-fl/tide/v2/core/services/testaccount"
)

// A request notes the use of its token (last_used_at): the first one, or one past domain.SeenEvery, moves it to
// now; a fresh one stays where it was.
func TestLastUsedThrottled(t *testing.T) {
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
	ctx, tx = testaccount.New(t, ctx, tx)

	create := createapitoken.Process(ctx, tx, createapitoken.Input{Name: "agent"})
	create.Run()
	if create.HasErr() {
		t.Fatalf("create: %v", create.GetErr())
	}
	id, token := create.GetResult().APIToken.ID, create.GetResult().Token
	lastUsed := func() time.Time {
		var at time.Time
		if err := tx.NewSelect().Model((*domain.APIToken)(nil)).Column("last_used_at").Where("id = ?", id).Scan(ctx, &at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	read := func() {
		process := readapitoken.Process(ctx, tx, token)
		process.Run()
		if process.HasErr() {
			t.Fatalf("read: %v", process.GetErr())
		}
	}
	set := func(at time.Time) {
		if _, err := tx.NewUpdate().Model((*domain.APIToken)(nil)).Set("last_used_at = ?", at).Where("id = ?", id).Exec(ctx); err != nil {
			t.Fatal(err)
		}
	}

	read()
	first := lastUsed()
	if first.IsZero() {
		t.Fatal("last_used_at is empty after the first request")
	}
	set(first.Add(-time.Hour))
	read()
	if got := lastUsed(); !got.Equal(first) {
		t.Errorf("last_used_at = %v after a request past %v, want it moved to now (%v)", got, domain.SeenEvery, first)
	}
	fresh := first.Add(-10 * time.Second)
	set(fresh)
	read()
	if got := lastUsed(); !got.Equal(fresh) {
		t.Errorf("last_used_at = %v after a request within %v, want it left at %v", got, domain.SeenEvery, fresh)
	}
}
