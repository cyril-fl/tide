package polldevicecode_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/approvedevicecode"
	"github.com/cyril-fl/tide/v2/core/services/process/createapitoken"
	"github.com/cyril-fl/tide/v2/core/services/process/createdevicecode"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
	"github.com/cyril-fl/tide/v2/core/services/process/editserversettings"
	"github.com/cyril-fl/tide/v2/core/services/process/polldevicecode"
	"github.com/cyril-fl/tide/v2/core/services/process/readapitoken"
	"github.com/cyril-fl/tide/v2/core/services/testaccount"
	"github.com/uptrace/bun"
)

// Every answer of a poll, from the code to its single token.
func TestPoll(t *testing.T) {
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
	// The settings row is the server's, other tests commit one: these tests start from the defaults.
	if _, err := tx.ExecContext(ctx, "DELETE FROM server_settings"); err != nil {
		t.Fatal(err)
	}

	start := func() createdevicecode.Result {
		t.Helper()
		process := createdevicecode.Process(context.Background(), tx, createdevicecode.Input{Name: " CLI – laptop "}, "https://notes.example.com")
		process.Run()
		if process.HasErr() {
			t.Fatalf("code: %v", process.GetErr())
		}
		return process.GetResult()
	}
	// poll sets the last poll back past the interval first, unless soon.
	poll := func(code string, soon bool, want error) createapitoken.Result {
		t.Helper()
		if !soon {
			setBack(t, tx, "polled_at = polled_at - interval '10 seconds'")
		}
		process := polldevicecode.Process(context.Background(), tx, polldevicecode.Input{DeviceCode: code})
		process.Run()
		if !errors.Is(process.GetErr(), want) {
			t.Fatalf("poll: err = %v, want %v", process.GetErr(), want)
		}
		return process.GetResult()
	}
	decide := func(code string, allow bool, want error) {
		t.Helper()
		process := approvedevicecode.Process(ctx, tx, approvedevicecode.Input{UserCode: code, Allow: allow})
		process.Run()
		if !errors.Is(process.GetErr(), want) {
			t.Fatalf("decide %s: err = %v, want %v", code, process.GetErr(), want)
		}
	}

	allowed := start()
	if allowed.VerificationURIComplete != "https://notes.example.com/device?code="+allowed.UserCode || strings.ContainsAny(allowed.UserCode, "AEIOU01") {
		t.Errorf("code = %+v, want the web app's /device and no vowel nor digit", allowed)
	}
	poll(allowed.DeviceCode, false, polldevicecode.ErrPending)
	poll(allowed.DeviceCode, true, polldevicecode.ErrSlowDown)
	decide(" "+strings.ToLower(allowed.UserCode)+" ", true, nil)
	decide(allowed.UserCode, false, approvedevicecode.ErrUnknownCode) // decided once
	token := poll(allowed.DeviceCode, false, nil)
	if !strings.HasPrefix(token.Token, "tide_cli_") || token.APIToken.Kind != domain.TokenCLI || token.APIToken.Name != "CLI – laptop" {
		t.Errorf("token = %+v, want a tide_cli_ token of kind cli, named", token)
	}
	if left := time.Until(token.APIToken.ExpiresAt); left < 89*24*time.Hour || left > 90*24*time.Hour {
		t.Errorf("token expires in %v, want the default 90 days", left)
	}
	read := readapitoken.Process(context.Background(), tx, token.Token)
	read.Run()
	if read.HasErr() || read.GetResult().ID != domain.UserID(ctx) || read.GetKind() != domain.TokenCLI {
		t.Errorf("read token: %v, account %s kind %s; want the account's cli token", read.GetErr(), read.GetResult().ID, read.GetKind())
	}
	poll(allowed.DeviceCode, false, polldevicecode.ErrExpired) // single use

	// The lifetime is the server's setting of now, read at each poll.
	week := "7d"
	edit := editserversettings.Process(ctx, tx, editserversettings.Input{CLITokenLifetime: &week})
	edit.Run()
	if edit.HasErr() {
		t.Fatalf("edit the settings: %v", edit.GetErr())
	}
	shorter := start()
	decide(shorter.UserCode, true, nil)
	if left := time.Until(poll(shorter.DeviceCode, false, nil).APIToken.ExpiresAt); left < 6*24*time.Hour || left > 7*24*time.Hour {
		t.Errorf("token expires in %v after cli_token_lifetime 7d, want 7 days", left)
	}

	denied := start()
	decide(denied.UserCode, false, nil)
	poll(denied.DeviceCode, false, polldevicecode.ErrDenied)

	expired := start()
	setBack(t, tx, "expires_at = current_timestamp - interval '1 second'")
	decide(expired.UserCode, true, approvedevicecode.ErrUnknownCode)
	poll(expired.DeviceCode, false, polldevicecode.ErrExpired)
	poll("unknown", false, polldevicecode.ErrExpired)
}

func setBack(t *testing.T, tx bun.IDB, set string) {
	t.Helper()
	if _, err := tx.NewUpdate().Model((*domain.DeviceCode)(nil)).Set(set).Where("true").Exec(context.Background()); err != nil {
		t.Fatal(err)
	}
}
