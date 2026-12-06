package listusers

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/createnote"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
	"github.com/cyril-fl/tide/v2/core/services/process/createsession"
	"github.com/cyril-fl/tide/v2/core/services/testaccount"
	"github.com/uptrace/bun"
)

// Every account is listed with its flags, its live notes and what it holds signed in; an account never signed in has no activity.
func TestListUsers(t *testing.T) {
	connected, err := connect()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	tx, err := connected.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	ctx, tx = testaccount.New(t, ctx, tx)
	userID := domain.UserID(ctx)
	var name string
	if err := tx.NewSelect().Model((*domain.User)(nil)).Column("name").Where("id = ?", userID).Scan(ctx, &name); err != nil {
		t.Fatal(err)
	}

	for _, content := range []string{"# Kept", "# Trashed"} {
		note := createnote.Process(ctx, tx, createnote.Input{Content: content})
		note.Run()
		if note.HasErr() {
			t.Fatalf("note: %v", note.GetErr())
		}
	}
	if _, err := tx.NewUpdate().Model((*domain.Item)(nil)).Set("deleted_at = current_timestamp").Where("id = (SELECT id FROM items WHERE user_id = ? AND kind = ? LIMIT 1)", userID, domain.NOTE).Exec(ctx); err != nil {
		t.Fatal(err)
	}
	seen := time.Now().Add(-3 * time.Hour).Truncate(time.Second)
	if _, err := tx.NewInsert().Model(&domain.Session{UserID: userID, TokenHash: "h-" + t.Name(), ExpiresAt: time.Now().Add(createsession.Lifetime), LastSeenAt: seen}).Exec(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.NewUpdate().Model((*domain.User)(nil)).Set("disabled = true").Where("id = ?", userID).Exec(ctx); err != nil {
		t.Fatal(err)
	}

	process := Process(ctx, tx)
	process.Run()
	if process.HasErr() {
		t.Fatalf("list: %v", process.GetErr())
	}
	rows := process.GetResult()
	i := slices.IndexFunc(rows, func(row Row) bool { return row.Name == name })
	if i < 0 {
		t.Fatalf("the disabled account is not listed: %+v", rows)
	}
	row := rows[i]
	if row.NotesSize == 0 || row.Trash != 1 || row.TrashSize == 0 {
		t.Errorf("storage = %+v, want the live text and the trashed note counted apart", row)
	}
	if !row.Disabled || row.Notes != 1 || row.Sessions != 1 || row.Tokens != 0 || !row.LastActive.Equal(seen) || row.Plan != "base" || row.Admin {
		t.Errorf("row = %+v, want 1 live note, 1 session, no token, the activity of the session, base plan, not admin", row)
	}
}

var connect = sync.OnceValues(func() (*bun.DB, error) {
	env := postgrey.NewEnvironment()
	env.ReadEnv()
	db := env.Connect()
	schema := createschema.Process(context.Background(), db)
	schema.Run()
	return db, schema.GetErr()
})
