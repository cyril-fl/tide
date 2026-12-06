package purgeinactive

import (
	"context"
	"testing"
	"time"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
	"github.com/cyril-fl/tide/v2/core/services/process/editserversettings"
	"github.com/cyril-fl/tide/v2/core/services/silo"
	"github.com/uptrace/bun"
)

// account makes an account created long ago, its session last seen at seen; admin or not.
func account(t *testing.T, ctx context.Context, tx bun.Tx, name string, seen time.Time, admin bool) string {
	t.Helper()
	long := time.Now().AddDate(-3, 0, 0)
	user := domain.User{Name: name + "-" + time.Now().Format("150405.000000000"), PasswordHash: "-", Admin: admin, CreatedAt: long, UpdatedAt: long}
	if err := tx.NewInsert().Model(&user).Returning("id").Scan(ctx); err != nil {
		t.Fatal(err)
	}
	session := domain.Session{UserID: user.ID, TokenHash: "hash-" + user.Name, ExpiresAt: time.Now().Add(time.Hour), CreatedAt: long, LastSeenAt: seen}
	if _, err := tx.NewInsert().Model(&session).Exec(ctx); err != nil {
		t.Fatal(err)
	}
	return user.ID
}

func TestPurgeInactive(t *testing.T) {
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
	if _, err := tx.ExecContext(ctx, "DELETE FROM server_settings"); err != nil {
		t.Fatal(err)
	}

	old := time.Now().AddDate(-2, 0, 0)
	gone := account(t, ctx, tx, "gone", old, false)
	active := account(t, ctx, tx, "active", time.Now(), false)
	admin := account(t, ctx, tx, "admin", old, true)
	exists := func(id string) bool {
		found, err := tx.NewSelect().Table("users").Where("id = ?", id).Exists(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return found
	}

	// never, the default: nothing goes.
	process := Process(ctx, tx, silo.NewMemory())
	process.Run()
	if process.HasErr() || process.GetResult() != 0 || !exists(gone) {
		t.Fatalf("never: purged %d, %v; want none", process.GetResult(), process.GetErr())
	}

	year := "1y"
	edit := editserversettings.Process(ctx, tx, editserversettings.Input{InactiveAccounts: &year})
	edit.Run()
	if edit.HasErr() {
		t.Fatal(edit.GetErr())
	}
	process = Process(ctx, tx, silo.NewMemory())
	process.Run()
	if process.HasErr() || process.GetResult() < 1 {
		t.Fatalf("1y: purged %d, %v", process.GetResult(), process.GetErr())
	}
	if exists(gone) || !exists(active) || !exists(admin) {
		t.Errorf("1y: gone %t, active %t, admin %t; want only the inactive account deleted", exists(gone), exists(active), exists(admin))
	}
}
