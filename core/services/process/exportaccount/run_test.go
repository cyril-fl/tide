package exportaccount

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/createapitoken"
	"github.com/cyril-fl/tide/v2/core/services/process/createnote"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
	"github.com/cyril-fl/tide/v2/core/services/secret"
	"github.com/cyril-fl/tide/v2/core/services/testaccount"
	"github.com/uptrace/bun"
)

// fill gives the account of ctx a note with a past version, an activity, a token and a session.
func fill(t *testing.T, ctx context.Context, tx bun.Tx, text string) {
	t.Helper()
	note := createnote.Process(ctx, tx, createnote.Input{Content: "# " + text})
	note.Run()
	if note.HasErr() {
		t.Fatalf("note: %v", note.GetErr())
	}
	version, err := domain.NewNoteVersion(ctx, note.GetResult().ID, "old "+text)
	if err != nil {
		t.Fatal(err)
	}
	title, err := secret.Seal(domain.UserID(ctx), "activity "+text)
	if err != nil {
		t.Fatal(err)
	}
	session := domain.Session{UserID: domain.UserID(ctx), TokenHash: "session-hash-" + text, ExpiresAt: time.Now().Add(time.Hour)}
	for _, model := range []any{&version, &domain.Activity{UserID: domain.UserID(ctx), Kind: "edit", Title: title, Source: "app"}, &session} {
		if _, err := tx.NewInsert().Model(model).Exec(ctx); err != nil {
			t.Fatalf("insert %T: %v", model, err)
		}
	}
	token := createapitoken.Process(ctx, tx, createapitoken.Input{Name: "token " + text})
	token.Run()
	if token.HasErr() {
		t.Fatalf("token: %v", token.GetErr())
	}
}

func TestExportAccount(t *testing.T) {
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
	other, otherTx := testaccount.New(t, ctx, tx)
	fill(t, other, otherTx, "other")
	ctx, tx = testaccount.New(t, ctx, tx)
	fill(t, ctx, tx, "mine")
	// testaccount's hash is "-", found in any JSON: a real-looking one instead.
	if _, err := tx.NewUpdate().Table("users").Set("password_hash = 'password-hash-secret'").Where("id = ?", domain.UserID(ctx)).Exec(ctx); err != nil {
		t.Fatal(err)
	}

	process := Process(ctx, tx)
	process.Run()
	if process.HasErr() {
		t.Fatalf("export: %v", process.GetErr())
	}
	account := process.GetResult()
	if account.User.ID != domain.UserID(ctx) || len(account.Versions) != 1 || len(account.Activity) != 1 || len(account.Tokens) != 1 || len(account.Sessions) != 1 {
		t.Fatalf("account = %+v; want this account with 1 version, activity, token and session", account)
	}
	if account.Versions[0].Content != "old mine" || account.Versions[0].Title != "mine" || account.Activity[0].Title != "activity mine" {
		t.Errorf("version %+v, activity %+v; want their texts opened", account.Versions[0], account.Activity[0])
	}

	raw, err := json.Marshal(account)
	if err != nil {
		t.Fatal(err)
	}
	var secrets struct{ PasswordHash, DataKey string }
	if err := tx.NewSelect().Table("users").Column("password_hash", "data_key").Where("id = ?", domain.UserID(ctx)).Scan(ctx, &secrets); err != nil {
		t.Fatal(err)
	}
	var tokenHash string
	if err := tx.NewSelect().Table("api_tokens").Column("token_hash").Where("user_id = ?", domain.UserID(ctx)).Scan(ctx, &tokenHash); err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{secrets.PasswordHash, secrets.DataKey, tokenHash, "session-hash-mine", "other"} {
		if strings.Contains(string(raw), leak) {
			t.Errorf("account.json holds %q: a secret or another account's data", leak)
		}
	}
}
