package listactivity

import (
	"context"
	"errors"
	"testing"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/activity"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
	"github.com/cyril-fl/tide/v2/core/services/secret"
	"github.com/cyril-fl/tide/v2/core/services/testaccount"
	"github.com/uptrace/bun"
)

func list(t *testing.T, ctx context.Context, tx bun.IDB, input Input) []Row {
	t.Helper()
	process := Process(ctx, tx, input)
	process.Run()
	if process.HasErr() {
		t.Fatal(process.GetErr())
	}
	return process.GetResult()
}

func name(t *testing.T, ctx context.Context, tx bun.IDB) string {
	t.Helper()
	var name string
	if err := tx.NewSelect().Table("users").Column("name").Where("id = ?", domain.UserID(ctx)).Scan(ctx, &name); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestListActivity(t *testing.T) {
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

	alice, aliceTx := testaccount.New(t, ctx, tx)
	bob, bobTx := testaccount.New(t, ctx, aliceTx)
	write := func(ctx context.Context, source string, entries ...activity.Entry) {
		t.Helper()
		if err := activity.Write(activity.WithSource(ctx, source), bobTx, entries...); err != nil {
			t.Fatal(err)
		}
	}
	write(alice, activity.App, activity.Entry{Kind: activity.Create, Title: "Old plan"})
	if _, err := bobTx.NewRaw("UPDATE activities SET at = at - interval '2 days' WHERE user_id = ?", domain.UserID(alice)).Exec(ctx); err != nil {
		t.Fatal(err)
	}
	write(alice, activity.CLI, activity.Entry{Kind: activity.Delete, Title: "Groceries"})
	write(bob, activity.MCP, activity.Entry{Kind: activity.Import, Count: 3})

	// A restarted server has no key loaded: the titles still open.
	secret.Forget(domain.UserID(alice))
	rows := list(t, ctx, bobTx, Input{Name: name(t, alice, bobTx), Period: "all"})
	if len(rows) != 2 || rows[0].Title != "Groceries" || rows[0].Source != activity.CLI || rows[1].Title != "Old plan" {
		t.Fatalf("alice, all: %+v; want Groceries then Old plan, the newest first", rows)
	}
	if rows := list(t, ctx, bobTx, Input{Name: name(t, alice, bobTx), Period: "1d"}); len(rows) != 1 || rows[0].Kind != activity.Delete {
		t.Errorf("alice, 1d: %+v; want the delete only", rows)
	}
	rows = list(t, ctx, bobTx, Input{Name: name(t, bob, bobTx)})
	if len(rows) != 1 || rows[0].Kind != activity.Import || rows[0].Count != 3 || rows[0].Account != name(t, bob, bobTx) {
		t.Errorf("bob: %+v; want his import of 3 notes only", rows)
	}
	if rows := list(t, ctx, bobTx, Input{Name: name(t, alice, bobTx), Kind: activity.Create, Period: "all"}); len(rows) != 1 || rows[0].Title != "Old plan" {
		t.Errorf("alice's creates: %+v", rows)
	}
}

func TestListActivityRefuses(t *testing.T) {
	process := Process(context.Background(), nil, Input{Period: "2w"})
	process.Run()
	if !errors.Is(process.GetErr(), ErrUnknownPeriod) {
		t.Errorf("2w: err = %v, want ErrUnknownPeriod", process.GetErr())
	}

	ctx := context.Background()
	env := postgrey.NewEnvironment()
	env.ReadEnv()
	db := env.Connect()
	defer db.Close()
	process = Process(ctx, db, Input{Name: "nobody-at-all"})
	process.Run()
	if !errors.Is(process.GetErr(), ErrNotFound) {
		t.Errorf("unknown account: err = %v, want ErrNotFound", process.GetErr())
	}
}
