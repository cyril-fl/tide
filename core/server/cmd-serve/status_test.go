package cmdserve

import (
	"context"
	"testing"
	"time"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
	"github.com/cyril-fl/tide/v2/core/services/silo"
)

// The row is the base's, committed: the test puts it back as it was (none) at the end.
func TestStatusPublisher(t *testing.T) {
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
	t.Cleanup(func() { db.ExecContext(context.Background(), "DELETE FROM server_status") })
	read := func() domain.ServerStatus {
		t.Helper()
		var status domain.ServerStatus
		if err := db.NewSelect().Model(&status).Where("id").Scan(ctx); err != nil {
			t.Fatal(err)
		}
		return status
	}

	mcp, _ := newSwitch(":8081")
	mcp.published = "127.0.0.1:8081"
	c := &controls{mcp: mcp, hasWeb: true}
	status := newStatusPublisher(db, c, options{addr: ":8080", published: "127.0.0.1:8080", web: "/web"}, "v1.2.3")
	c.mcp.changed = func() { status.beat(ctx) }
	c.changed = c.mcp.changed

	// The start.
	if err := status.publish(ctx); err != nil {
		t.Fatal(err)
	}
	first := read()
	if first.Version != "v1.2.3" || first.APIAddr != "127.0.0.1:8080" || first.APIListen != ":8080" || first.WebAddr != "/web" || first.MCPAddr != "" ||
		time.Since(first.StartedAt) > time.Minute || time.Since(first.HeartbeatAt) > time.Minute {
		t.Fatalf("row at the start = %+v", first)
	}

	// A heartbeat keeps the start and moves the beat.
	time.Sleep(10 * time.Millisecond)
	status.beat(ctx)
	beat := read()
	if !beat.StartedAt.Equal(first.StartedAt) || !beat.HeartbeatAt.After(first.HeartbeatAt) {
		t.Fatalf("after a beat = %+v, first %+v", beat, first)
	}

	// The MCP starting and stopping is published at once, with no tick.
	mcp.set(true)
	if got := read(); got.MCPAddr != "127.0.0.1:8081" || got.MCPListen != ":8081" {
		t.Errorf("mcp_addr, mcp_listen with the MCP running = %q, %q", got.MCPAddr, got.MCPListen)
	}
	mcp.set(false)
	if got := read(); got.MCPAddr != "" || got.MCPListen != "" {
		t.Errorf("mcp_addr, mcp_listen with the MCP stopped = %q, %q", got.MCPAddr, got.MCPListen)
	}

	// So is the web app, and the failures go out at the next beat.
	c.apply(domain.ServerSettings{WebEnabled: true})
	if !read().WebOn {
		t.Error("web_on false with the web app on")
	}
	recent = errorLog{}
	t.Cleanup(func() { recent = errorLog{} })
	report("boom")
	status.beat(ctx)
	if got := read().Errors; len(got) != 1 || got[0].Text != "boom" {
		t.Errorf("errors = %+v, want the one reported", got)
	}

	// Cleanup notes when it ended, and a beat keeps it.
	if err := Cleanup(ctx, db, silo.NewMemory()); err != nil {
		t.Fatal(err)
	}
	cleaned := read().CleanedAt
	status.beat(ctx)
	if cleaned.IsZero() || !read().CleanedAt.Equal(cleaned) {
		t.Errorf("cleaned_at = %s, then %s after a beat", cleaned, read().CleanedAt)
	}

	// A clean stop is marked at once, and the next start clears it.
	status.stop()
	if stopped := read(); stopped.StoppedAt.IsZero() || !stopped.StartedAt.Equal(first.StartedAt) {
		t.Fatalf("row after stop = %+v", stopped)
	}
	if err := status.publish(ctx); err != nil {
		t.Fatal(err)
	}
	if got := read().StoppedAt; !got.IsZero() {
		t.Errorf("stopped_at after a restart = %s, want cleared", got)
	}
}
