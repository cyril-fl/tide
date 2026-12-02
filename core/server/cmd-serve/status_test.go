package cmdserve

import (
	"context"
	"testing"
	"time"

	"github.com/cyril-fl/tide/core/domain"
	"github.com/cyril-fl/tide/core/services/postgrey"
	"github.com/cyril-fl/tide/core/services/process/createschema"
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
	status := newStatusPublisher(db, mcp, options{published: "127.0.0.1:8080", web: "/web"}, "v1.2.3")
	mcp.changed = func() { status.beat(ctx) }

	// The start.
	if err := status.publish(ctx); err != nil {
		t.Fatal(err)
	}
	first := read()
	if first.Version != "v1.2.3" || first.APIAddr != "127.0.0.1:8080" || first.WebAddr != "/web" || first.MCPAddr != "" ||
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
	if got := read().MCPAddr; got != "127.0.0.1:8081" {
		t.Errorf("mcp_addr with the MCP running = %q", got)
	}
	mcp.set(false)
	if got := read().MCPAddr; got != "" {
		t.Errorf("mcp_addr with the MCP stopped = %q", got)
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
