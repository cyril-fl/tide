package readserversettings

import (
	"context"
	"errors"
	"testing"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
	"github.com/uptrace/bun"
)

func newTx(t *testing.T) (context.Context, bun.Tx) {
	t.Helper()
	ctx := context.Background()
	env := postgrey.NewEnvironment()
	env.ReadEnv()
	db := env.Connect()
	t.Cleanup(func() { db.Close() })

	schema := createschema.Process(ctx, db)
	schema.Run()
	if schema.HasErr() {
		t.Fatalf("create schema: %v", schema.GetErr())
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tx.Rollback() })
	// The table is the server's: the test base may hold a row from another test.
	if _, err := tx.ExecContext(ctx, "DELETE FROM server_settings"); err != nil {
		t.Fatal(err)
	}
	return ctx, tx
}

func read(t *testing.T, ctx context.Context, tx bun.Tx, initial *domain.ServerSettings) domain.ServerSettings {
	t.Helper()
	process := Process(ctx, tx, initial)
	process.Run()
	if process.HasErr() {
		t.Fatalf("read: %v", process.GetErr())
	}
	return process.GetResult()
}

func TestFirstReadStoresInitial(t *testing.T) {
	ctx, tx := newTx(t)

	got := read(t, ctx, tx, &domain.ServerSettings{McpEnabled: false, AddUserMode: "public", CLITokenLifetime: "7d", InactiveAccounts: "1y"})
	if got.McpEnabled || got.AddUserMode != "public" || got.CLITokenLifetime != "7d" || got.InactiveAccounts != "1y" {
		t.Fatalf("first read = %+v", got)
	}

	// The row is there: other initial values are ignored.
	got = read(t, ctx, tx, &domain.ServerSettings{McpEnabled: true, AddUserMode: "invitation", CLITokenLifetime: "never", InactiveAccounts: "never"})
	if got.McpEnabled || got.AddUserMode != "public" || got.CLITokenLifetime != "7d" {
		t.Fatalf("second read = %+v, want the stored row", got)
	}
}

func TestNoInitialGivesDefaultsAndStoresNothing(t *testing.T) {
	ctx, tx := newTx(t)

	if got := read(t, ctx, tx, nil); got != Defaults() {
		t.Fatalf("read = %+v, want %+v", got, Defaults())
	}
	count, err := tx.NewSelect().Model((*domain.ServerSettings)(nil)).Count(ctx)
	if err != nil || count != 0 {
		t.Fatalf("rows = %d, err = %v, want none", count, err)
	}
}

func TestInvalidInitial(t *testing.T) {
	ctx, tx := newTx(t)

	for name, tc := range map[string]struct {
		settings domain.ServerSettings
		want     error
	}{
		"mode":     {domain.ServerSettings{AddUserMode: "open", CLITokenLifetime: "7d"}, ErrInvalidAddUserMode},
		"lifetime": {domain.ServerSettings{AddUserMode: "public", CLITokenLifetime: "2d"}, ErrInvalidLifetime},
		"inactive": {domain.ServerSettings{AddUserMode: "public", CLITokenLifetime: "7d", InactiveAccounts: "3d"}, ErrInvalidInactive},
	} {
		settings := tc.settings
		process := Process(ctx, tx, &settings)
		process.Run()
		if !errors.Is(process.GetErr(), tc.want) {
			t.Errorf("%s: err = %v, want %v", name, process.GetErr(), tc.want)
		}
	}
}
