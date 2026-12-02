package editserversettings

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/cyril-fl/tide/core/domain"
	"github.com/cyril-fl/tide/core/services/postgrey"
	"github.com/cyril-fl/tide/core/services/process/createschema"
	"github.com/cyril-fl/tide/core/services/process/readserversettings"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/driver/pgdriver"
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
	if _, err := tx.ExecContext(ctx, "DELETE FROM server_settings"); err != nil {
		t.Fatal(err)
	}
	return ctx, tx
}

func edit(ctx context.Context, tx bun.IDB, key, value string) (domain.ServerSettings, error) {
	input, err := ParseInput(key, value)
	if err != nil {
		return domain.ServerSettings{}, err
	}
	process := Process(ctx, tx, input)
	process.Run()
	return process.GetResult(), process.GetErr()
}

func TestEditChangesTheRow(t *testing.T) {
	ctx, tx := newTx(t)

	// No row yet: it is made from the defaults, with the change.
	got, err := edit(ctx, tx, "mcp_enabled", "false")
	if err != nil || got.McpEnabled || got.AddUserMode != domain.AddUserModes[0] {
		t.Fatalf("first edit = %+v, %v", got, err)
	}
	if _, err = edit(ctx, tx, "add_user_mode", "public"); err != nil {
		t.Fatal(err)
	}
	if _, err = edit(ctx, tx, "cli_token_lifetime", "never"); err != nil {
		t.Fatal(err)
	}
	if _, err = edit(ctx, tx, "web_enabled", "false"); err != nil {
		t.Fatal(err)
	}

	read := readserversettings.Process(ctx, tx, nil)
	read.Run()
	want := domain.ServerSettings{ID: true, McpEnabled: false, WebEnabled: false, AddUserMode: "public", CLITokenLifetime: "never"}
	if read.HasErr() || read.GetResult() != want {
		t.Fatalf("row = %+v, %v, want %+v", read.GetResult(), read.GetErr(), want)
	}
}

func TestEditRefusesInvalid(t *testing.T) {
	ctx, tx := newTx(t)

	for _, tc := range []struct {
		key, value string
		want       error
	}{
		{"add_user_mode", "open", ErrInvalidAddUserMode},
		{"cli_token_lifetime", "2d", ErrInvalidLifetime},
		{"mcp_enabled", "maybe", ErrInvalidBool},
		{"addr", ":1", ErrUnknownKey},
	} {
		if _, err := edit(ctx, tx, tc.key, tc.value); !errors.Is(err, tc.want) {
			t.Errorf("%s=%s: err = %v, want %v", tc.key, tc.value, err, tc.want)
		}
	}
	process := Process(ctx, tx, Input{})
	process.Run()
	if !errors.Is(process.GetErr(), ErrNothingToChange) {
		t.Errorf("empty input: err = %v", process.GetErr())
	}
	// A refused edit leaves no row behind.
	if count, _ := tx.NewSelect().Model((*domain.ServerSettings)(nil)).Count(ctx); count != 0 {
		t.Errorf("rows = %d, want 0", count)
	}
}

// Two edits of different keys at once both stay: the second waits for the first's lock and reads its result.
func TestConcurrentEdits(t *testing.T) {
	ctx := context.Background()
	env := postgrey.NewEnvironment()
	env.ReadEnv()
	db := env.Connect()
	defer db.Close()
	schema := createschema.Process(ctx, db)
	schema.Run()
	if schema.HasErr() {
		t.Fatal(schema.GetErr())
	}
	t.Cleanup(func() { db.ExecContext(ctx, "DELETE FROM server_settings") })

	for range 20 {
		db.ExecContext(ctx, "DELETE FROM server_settings")
		var wg sync.WaitGroup
		for key, value := range map[string]string{"mcp_enabled": "false", "add_user_mode": "public", "cli_token_lifetime": "never"} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, err := edit(ctx, db, key, value); err != nil {
					t.Error(err)
				}
			}()
		}
		wg.Wait()

		read := readserversettings.Process(ctx, db, nil)
		read.Run()
		want := domain.ServerSettings{ID: true, McpEnabled: false, WebEnabled: true, AddUserMode: "public", CLITokenLifetime: "never"}
		if read.GetResult() != want {
			t.Fatalf("row = %+v, want %+v", read.GetResult(), want)
		}
	}
}

// A listener on Channel hears the change once it is committed.
func TestEditNotifies(t *testing.T) {
	ctx := context.Background()
	env := postgrey.NewEnvironment()
	env.ReadEnv()
	db := env.Connect()
	defer db.Close()
	schema := createschema.Process(ctx, db)
	schema.Run()
	if schema.HasErr() {
		t.Fatal(schema.GetErr())
	}
	var saved domain.ServerSettings
	hadRow := db.NewSelect().Model(&saved).Where("id").Scan(ctx) == nil
	t.Cleanup(func() {
		db.ExecContext(ctx, "DELETE FROM server_settings")
		if hadRow {
			db.NewInsert().Model(&saved).Exec(ctx)
		}
	})

	listener := pgdriver.NewListener(db)
	defer listener.Close()
	if err := listener.Listen(ctx, Channel); err != nil {
		t.Fatal(err)
	}

	input, _ := ParseInput("mcp_enabled", "true")
	process := Process(ctx, db, input)
	process.Run()
	if process.HasErr() {
		t.Fatal(process.GetErr())
	}
	select {
	case <-listener.Channel():
	case <-time.After(5 * time.Second):
		t.Fatal("no notification on " + Channel)
	}
}
