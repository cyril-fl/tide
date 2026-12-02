package readserverstatus

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/createfile"
	"github.com/cyril-fl/tide/v2/core/services/process/createfolder"
	"github.com/cyril-fl/tide/v2/core/services/process/createnote"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
	"github.com/cyril-fl/tide/v2/core/services/process/deleteitems"
	"github.com/cyril-fl/tide/v2/core/services/process/writeserverstatus"
	"github.com/cyril-fl/tide/v2/core/services/secret"
	"github.com/cyril-fl/tide/v2/core/services/silo"
	"github.com/cyril-fl/tide/v2/core/services/testaccount"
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
	if _, err := tx.ExecContext(ctx, "DELETE FROM server_status"); err != nil {
		t.Fatal(err)
	}
	return ctx, tx
}

func memory(context.Context) (silo.Store, error) {
	return silo.NewMemory(), nil
}

func read(t *testing.T, ctx context.Context, tx bun.Tx, connect func(context.Context) (silo.Store, error)) Status {
	t.Helper()
	process := Process(ctx, tx, connect)
	process.Run()
	if process.HasErr() {
		t.Fatalf("read: %v", process.GetErr())
	}
	return process.GetResult()
}

func write(t *testing.T, ctx context.Context, tx bun.Tx, status domain.ServerStatus) {
	t.Helper()
	process := writeserverstatus.Process(ctx, tx, status)
	process.Run()
	if process.HasErr() {
		t.Fatalf("write: %v", process.GetErr())
	}
}

func TestNoServe(t *testing.T) {
	ctx, tx := newTx(t)

	got := read(t, ctx, tx, memory)
	if got.Server != nil || got.Running {
		t.Fatalf("no serve ever ran, got server %+v, running %t", got.Server, got.Running)
	}
	if !got.Silo.OK || got.Silo.Error != "" {
		t.Fatalf("silo = %t %q, want reachable", got.Silo.OK, got.Silo.Error)
	}
}

func TestStatusIsWrittenThenRefreshed(t *testing.T) {
	ctx, tx := newTx(t)
	started := time.Now().Add(-time.Hour).Truncate(time.Second)
	status := domain.ServerStatus{Version: "v1.2.3", StartedAt: started, APIAddr: "127.0.0.1:8080", WebAddr: "/web"}

	write(t, ctx, tx, status)
	first := read(t, ctx, tx, memory)
	if first.Server == nil || first.Server.Version != "v1.2.3" || first.Server.APIAddr != "127.0.0.1:8080" ||
		first.Server.WebAddr != "/web" || first.Server.MCPAddr != "" || !first.Server.StartedAt.Equal(started) {
		t.Fatalf("row = %+v", first.Server)
	}
	if !first.Running {
		t.Fatal("a heartbeat of now is a running serve")
	}

	// The heartbeat beats again, and the MCP starts: one row, updated.
	time.Sleep(10 * time.Millisecond)
	status.MCPAddr = "127.0.0.1:8081"
	write(t, ctx, tx, status)
	second := read(t, ctx, tx, memory)
	if !second.Server.HeartbeatAt.After(first.Server.HeartbeatAt) || second.Server.MCPAddr != "127.0.0.1:8081" {
		t.Fatalf("not refreshed: before %+v, after %+v", first.Server, second.Server)
	}
	count, err := tx.NewSelect().Model((*domain.ServerStatus)(nil)).Count(ctx)
	if err != nil || count != 1 {
		t.Fatalf("rows = %d, err = %v, want one", count, err)
	}
}

func TestStaleHeartbeatIsStopped(t *testing.T) {
	ctx, tx := newTx(t)

	write(t, ctx, tx, domain.ServerStatus{Version: "v1", StartedAt: time.Now(), HeartbeatAt: time.Now().Add(-domain.ServerStaleAfter - time.Second)})
	if got := read(t, ctx, tx, memory); got.Server == nil || got.Running {
		t.Fatalf("server %+v, running %t, want a row of a stopped serve", got.Server, got.Running)
	}
}

func TestCleanStopIsStopped(t *testing.T) {
	ctx, tx := newTx(t)

	write(t, ctx, tx, domain.ServerStatus{Version: "v1", StartedAt: time.Now(), StoppedAt: time.Now()})
	if got := read(t, ctx, tx, memory); got.Server == nil || got.Running {
		t.Fatalf("server %+v, running %t, want a serve stopped at once, its heartbeat still fresh", got.Server, got.Running)
	}
}

// The counts cross the accounts: the base of the test may hold others' rows, so they are read as a difference.
func TestCountsCrossAccounts(t *testing.T) {
	ctx, tx := newTx(t)
	before := read(t, ctx, tx, memory).Usage
	store := silo.NewMemory()

	ctxA, txA := testaccount.New(t, ctx, tx)
	ctxB, txB := testaccount.New(t, ctx, tx)
	var trashed string
	for _, account := range []struct {
		ctx   context.Context
		tx    bun.Tx
		notes int
	}{{ctxA, txA, 2}, {ctxB, txB, 1}} {
		for range account.notes {
			note := createnote.Process(account.ctx, account.tx, createnote.Input{Content: "# note"})
			note.Run()
			if note.HasErr() {
				t.Fatal(note.GetErr())
			}
			trashed = note.GetResult().ID
		}
		folder := createfolder.Process(account.ctx, account.tx, createfolder.Input{Title: "folder"})
		folder.Run()
		if folder.HasErr() {
			t.Fatal(folder.GetErr())
		}
		file := createfile.Process(account.ctx, account.tx, store, createfile.Input{Name: "a", Data: []byte("\x89PNG\r\n\x1a\n")})
		file.Run()
		if file.HasErr() {
			t.Fatal(file.GetErr())
		}
	}
	// One note of B in the trash.
	trash := deleteitems.Process(ctxB, txB, domain.NOTE, []string{trashed})
	trash.Run()
	if trash.HasErr() {
		t.Fatal(trash.GetErr())
	}
	// Who was seen when: A uses a session now, B an API token two days ago, and a third account has been seen by nobody.
	userA, userB := domain.UserID(ctxA), domain.UserID(ctxB)
	for _, row := range []struct {
		ctx context.Context
		row any
	}{
		{ctx, &domain.Session{UserID: userA, TokenHash: "s-" + userA, ExpiresAt: time.Now().Add(time.Hour), LastSeenAt: time.Now().Add(-time.Minute)}},
		{ctxB, &domain.APIToken{UserID: userB, Name: sealed(t, ctxB, "old"), TokenHash: "t-" + userB, LastUsedAt: time.Now().Add(-48 * time.Hour)}},
	} {
		if _, err := tx.NewInsert().Model(row.row).Exec(row.ctx); err != nil {
			t.Fatalf("%T: %v", row.row, err)
		}
	}
	if _, err := tx.NewUpdate().Model((*domain.User)(nil)).Set("disabled = true").Where("id = ?", userB).Exec(ctx); err != nil {
		t.Fatal(err)
	}

	after := read(t, ctx, tx, memory).Usage
	for name, want := range map[string][2]int64{
		"accounts":   {after.Accounts - before.Accounts, 2},
		"disabled":   {after.Disabled - before.Disabled, 1},
		"online":     {after.Online - before.Online, 1},
		"active 7d":  {after.Active7d - before.Active7d, 2},
		"files":      {after.Files - before.Files, 2},
		"files size": {after.FilesSize - before.FilesSize, 16},
		"trash":      {after.Trash - before.Trash, 1},
	} {
		if want[0] != want[1] {
			t.Errorf("%s: +%d, want +%d", name, want[0], want[1])
		}
	}
	if after.TrashSize <= before.TrashSize || after.TrashRetentionDays != 30 {
		t.Errorf("trash size %d -> %d, retention %d d; want the trashed note counted, 30 days", before.TrashSize, after.TrashSize, after.TrashRetentionDays)
	}
}

// The base and Silo are described: the figures are real ones, not zeros.
func TestServiceDetails(t *testing.T) {
	ctx, tx := newTx(t)
	t.Setenv("S3_BUCKET", " tide-test ")

	got := read(t, ctx, tx, memory)
	if got.Postgres.Version == "" || got.Postgres.Size <= 0 || got.Postgres.Connections < 1 {
		t.Errorf("postgres = %+v, want its version, size and at least this connection", got.Postgres)
	}
	if got.Silo.Bucket != "tide-test" {
		t.Errorf("bucket = %q, want the trimmed S3_BUCKET", got.Silo.Bucket)
	}
}

func sealed(t *testing.T, ctx context.Context, name string) secret.Text {
	t.Helper()
	text, err := secret.Seal(domain.UserID(ctx), name)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

type brokenSilo struct{ silo.Store }

func (brokenSilo) Ping(context.Context) error { return errors.New("connection refused") }

func TestUnreachableSiloIsReported(t *testing.T) {
	ctx, tx := newTx(t)
	write(t, ctx, tx, domain.ServerStatus{Version: "v1", StartedAt: time.Now()})

	for name, connect := range map[string]func(context.Context) (silo.Store, error){
		"ping":    func(context.Context) (silo.Store, error) { return brokenSilo{silo.NewMemory()}, nil },
		"connect": func(context.Context) (silo.Store, error) { return nil, errors.New("connection refused") },
	} {
		got := read(t, ctx, tx, connect)
		if got.Silo.OK || got.Silo.Error != "connection refused" {
			t.Errorf("%s: silo = %t %q, want the error", name, got.Silo.OK, got.Silo.Error)
		}
		// The rest is read all the same.
		if got.Server == nil || !got.Running {
			t.Errorf("%s: server %+v, running %t", name, got.Server, got.Running)
		}
	}
}

func TestSiloTimeout(t *testing.T) {
	ctx, tx := newTx(t)
	hang := func(ctx context.Context) (silo.Store, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}

	start := time.Now()
	got := read(t, ctx, tx, hang)
	if got.Silo.OK || got.Silo.Error == "" {
		t.Fatalf("silo = %t %q, want a timeout reported", got.Silo.OK, got.Silo.Error)
	}
	if took := time.Since(start); took > SiloTimeout+2*time.Second {
		t.Fatalf("took %s, the check must stop at %s", took, SiloTimeout)
	}
}

func TestLatencies(t *testing.T) {
	ctx, tx := newTx(t)

	got := read(t, ctx, tx, memory)
	if got.Postgres.Latency <= 0 || got.Silo.Latency <= 0 {
		t.Errorf("latencies = %s, %s; want both measured", got.Postgres.Latency, got.Silo.Latency)
	}
	got = read(t, ctx, tx, func(context.Context) (silo.Store, error) { return nil, errors.New("connection refused") })
	if got.Silo.Latency != 0 {
		t.Errorf("silo latency = %s, want none for a Silo that does not answer", got.Silo.Latency)
	}
}

// An unreachable base is the error, and Silo is checked all the same.
func TestUnreachableBaseStillChecksSilo(t *testing.T) {
	ctx, tx := newTx(t)
	canceled, cancel := context.WithCancel(ctx)
	cancel()

	process := Process(canceled, tx, memory)
	process.Run()
	if !process.HasErr() {
		t.Fatal("no error for a base that does not answer")
	}
	if got := process.GetResult(); !got.Silo.OK || got.Server != nil {
		t.Errorf("silo = %t, server %+v; want Silo read and no serve row", got.Silo.OK, got.Server)
	}
}

// The running serve is asked on the address it listens on: the API answers anything, the web app must give a page,
// the MCP is only tried while it runs. A serve that does not answer is said so.
func TestProbes(t *testing.T) {
	ctx, tx := newTx(t)
	serve := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer serve.Close()
	addr := strings.TrimPrefix(serve.URL, "http://")

	write(t, ctx, tx, domain.ServerStatus{Version: "v1", StartedAt: time.Now(), APIListen: "127.0.0.1:1", APIAddr: addr, WebOn: true})
	got := read(t, ctx, tx, memory)
	if !got.API.OK || !got.Web.OK || got.MCP.Tried {
		t.Fatalf("api %+v, web %+v, mcp %+v; want api and web answering on the published address, mcp not tried", got.API, got.Web, got.MCP)
	}

	serve.Close()
	write(t, ctx, tx, domain.ServerStatus{Version: "v1", StartedAt: time.Now(), APIListen: addr, MCPListen: addr})
	got = read(t, ctx, tx, memory)
	if got.API.OK || got.API.Error == "" || !got.MCP.Tried || got.MCP.OK || got.Web.Tried {
		t.Fatalf("api %+v, mcp %+v, web %+v; want api and mcp failing, web off not tried", got.API, got.MCP, got.Web)
	}
}
