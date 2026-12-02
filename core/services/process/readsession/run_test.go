package readsession_test

import (
	"context"
	"testing"
	"time"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/password"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
	"github.com/cyril-fl/tide/v2/core/services/process/readsession"
	"github.com/cyril-fl/tide/v2/core/services/testaccount"
)

// A request notes the use of its session (last_seen_at) only once per domain.SeenEvery: a stale one moves to now, a
// fresh one stays where it was.
func TestLastSeenThrottled(t *testing.T) {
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

	// current_timestamp is the start of the transaction: the same at each request below.
	session := domain.Session{UserID: domain.UserID(ctx), TokenHash: password.TokenHash("tok-" + t.Name()), ExpiresAt: time.Now().Add(time.Hour)}
	if _, err := tx.NewInsert().Model(&session).Exec(ctx); err != nil {
		t.Fatal(err)
	}
	lastSeen := func() time.Time {
		var at time.Time
		if err := tx.NewSelect().Model(&session).Column("last_seen_at").WherePK().Scan(ctx, &at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	read := func() {
		process := readsession.Process(ctx, tx, "tok-"+t.Name())
		process.Run()
		if process.HasErr() {
			t.Fatalf("read: %v", process.GetErr())
		}
	}

	stale := time.Now().Add(-time.Hour)
	if _, err := tx.NewUpdate().Model(&session).Set("last_seen_at = ?", stale).WherePK().Exec(ctx); err != nil {
		t.Fatal(err)
	}
	read()
	moved := lastSeen()
	if !moved.After(stale.Add(time.Minute)) {
		t.Fatalf("last_seen_at = %v after a request, want it moved from %v", moved, stale)
	}

	fresh := moved.Add(-10 * time.Second)
	if _, err := tx.NewUpdate().Model(&session).Set("last_seen_at = ?", fresh).WherePK().Exec(ctx); err != nil {
		t.Fatal(err)
	}
	read()
	if got := lastSeen(); !got.Equal(fresh) {
		t.Errorf("last_seen_at = %v after a request within %v, want it left at %v", got, domain.SeenEvery, fresh)
	}
}
