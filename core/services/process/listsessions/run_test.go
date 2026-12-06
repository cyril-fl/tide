package listsessions

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/createapitoken"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
	"github.com/cyril-fl/tide/v2/core/services/testaccount"
	"github.com/uptrace/bun"
)

// The live sessions and tokens of the account are listed, the newest first; an expired session, another account's
// and the hashes are not.
func TestListSessions(t *testing.T) {
	ctx, tx := base(t)
	userID := domain.UserID(ctx)
	insert := func(ctx context.Context, session domain.Session) {
		t.Helper()
		if _, err := tx.NewInsert().Model(&session).Exec(ctx); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().Truncate(time.Second)
	insert(ctx, domain.Session{UserID: userID, TokenHash: "live-" + t.Name(), CreatedAt: now.Add(-2 * time.Hour), LastSeenAt: now.Add(-time.Hour), ExpiresAt: now.Add(time.Hour)})
	insert(ctx, domain.Session{UserID: userID, TokenHash: "old-" + t.Name(), CreatedAt: now.Add(-48 * time.Hour), ExpiresAt: now.Add(-time.Hour)})

	api := createapitoken.Process(ctx, tx, createapitoken.Input{Name: "script"})
	api.Run()
	if api.HasErr() {
		t.Fatalf("token: %v", api.GetErr())
	}
	other, _ := testaccount.New(t, context.Background(), tx)
	insert(other, domain.Session{UserID: domain.UserID(other), TokenHash: "other-" + t.Name(), ExpiresAt: now.Add(time.Hour)})

	process := Process(ctx, tx)
	process.Run()
	if process.HasErr() {
		t.Fatalf("list: %v", process.GetErr())
	}
	rows := process.GetResult()
	if len(rows) != 2 || rows[0].Kind != KindToken || rows[0].Client != "script" || rows[1].Kind != KindSession || rows[1].Client != WebClient {
		t.Fatalf("rows = %+v, want the token then the live session of the account", rows)
	}
	if !rows[1].LastUsedAt.Equal(now.Add(-time.Hour)) || !rows[1].ExpiresAt.Equal(now.Add(time.Hour)) {
		t.Errorf("session = %+v, want its last use and its expiry", rows[1])
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), api.GetResult().Token) || strings.Contains(strings.ToLower(string(raw)), "hash") {
		t.Errorf("json = %s, want no token and no hash", raw)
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

// base gives a transaction rolled back at the end, with an account in ctx.
func base(t *testing.T) (context.Context, bun.Tx) {
	t.Helper()
	ctx := context.Background()
	tx, err := connected().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tx.Rollback() })
	ctx, tx = testaccount.New(t, ctx, tx)
	return ctx, tx
}
