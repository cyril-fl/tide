package cmdserve

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
	"github.com/cyril-fl/tide/v2/core/services/process/editserversettings"
	"github.com/cyril-fl/tide/v2/core/services/process/restartserver"
	"github.com/uptrace/bun"
)

func newSwitch(addr string) (*serverSwitch, chan error) {
	failed := make(chan error, 1)
	return &serverSwitch{name: "MCP", addr: addr, failed: failed, build: func() *http.Server {
		return &http.Server{Addr: "127.0.0.1:0", Handler: http.NotFoundHandler()}
	}}, failed
}

func (m *serverSwitch) running() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.server != nil
}

func TestMcpSwitch(t *testing.T) {
	mcp, failed := newSwitch(":8081")

	mcp.set(false)
	if mcp.running() {
		t.Fatal("stopping a stopped MCP started it")
	}
	mcp.set(true)
	first := mcp.server
	mcp.set(true)
	if !mcp.running() || mcp.server != first {
		t.Fatal("starting a started MCP must keep the same server")
	}
	mcp.set(false)
	if mcp.running() {
		t.Fatal("the MCP is still running after set(false)")
	}
	mcp.set(true)
	if !mcp.running() || mcp.server == first {
		t.Fatal("the MCP did not start again with a new server")
	}
	mcp.set(false)

	select {
	case err := <-failed:
		t.Fatalf("a stopped MCP reported %v", err)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestMcpSwitchFailure(t *testing.T) {
	mcp, failed := newSwitch(":8081")
	mcp.build = func() *http.Server { return &http.Server{Addr: "not an address"} }
	mcp.set(true)

	select {
	case err := <-failed:
		if err == nil {
			t.Fatal("a nil failure")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a start that failed was not reported")
	}
}

func TestMcpSwitchWithoutAddress(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	mcp, _ := newSwitch("")
	mcp.set(true)
	mcp.set(true)
	if mcp.running() {
		t.Fatal("the MCP started with no --mcp-addr")
	}
	if got := bytes.Count(logs.Bytes(), []byte("its address is empty")); got != 1 {
		t.Errorf("logged the ignored setting %d times, want once: %q", got, logs.String())
	}
}

// The MCP follows mcp_enabled as an admin changes it in the base, heard through Postgres, also after the listener's
// connection was cut. The row is the base's, committed: the test puts it back as it was (none) at the end.
func TestWatchSettings(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	env := postgrey.NewEnvironment()
	env.ReadEnv()
	db := env.Connect()
	t.Cleanup(func() { db.Close() })
	schema := createschema.Process(ctx, db)
	schema.Run()
	if schema.HasErr() {
		t.Fatalf("create schema: %v", schema.GetErr())
	}
	t.Cleanup(func() { db.ExecContext(context.Background(), "DELETE FROM server_settings") })
	listenRetry = 10 * time.Millisecond
	t.Cleanup(func() { listenRetry = 5 * time.Second })

	setMcp(t, ctx, db, true)
	mcp, _ := newSwitch(":8081")
	watched := make(chan struct{})
	go func() {
		watchSettings(ctx, db, &controls{mcp: mcp})
		close(watched)
	}()

	waitFor(t, "the MCP started at the start", true, mcp)
	setMcp(t, ctx, db, false)
	waitFor(t, "the MCP stopped by mcp_enabled false", false, mcp)
	setMcp(t, ctx, db, true)
	waitFor(t, "the MCP started again by mcp_enabled true", true, mcp)

	// The listener's connection is cut, then the setting changes: read again once listening again.
	if _, err := db.ExecContext(ctx, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity
		WHERE datname = current_database() AND query LIKE 'LISTEN%'`); err != nil {
		t.Fatal(err)
	}
	setMcp(t, ctx, db, false)
	waitFor(t, "the MCP stopped after a reconnection", false, mcp)

	cancel()
	select {
	case <-watched:
	case <-time.After(5 * time.Second):
		t.Fatal("the watcher did not stop with its context")
	}
}

func setMcp(t *testing.T, ctx context.Context, db bun.IDB, enabled bool) {
	t.Helper()
	process := editserversettings.Process(ctx, db, editserversettings.Input{McpEnabled: &enabled})
	process.Run()
	if process.HasErr() {
		t.Fatalf("edit the settings: %v", process.GetErr())
	}
}

func waitFor(t *testing.T, what string, running bool, mcp *serverSwitch) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for mcp.running() != running {
		if time.Now().After(deadline) {
			t.Fatalf("%s: not seen within 10 s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// The order of restartserver stops the MCP and starts it again with a new server, when mcp_enabled is on; one that is off
// stays off. Another order on the channel changes nothing.
func TestWatchRestart(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	env := postgrey.NewEnvironment()
	env.ReadEnv()
	db := env.Connect()
	t.Cleanup(func() { db.Close() })
	schema := createschema.Process(ctx, db)
	schema.Run()
	if schema.HasErr() {
		t.Fatalf("create schema: %v", schema.GetErr())
	}
	t.Cleanup(func() { db.ExecContext(context.Background(), "DELETE FROM server_settings") })

	setMcp(t, ctx, db, true)
	mcp, _ := newSwitch(":8081")
	watched := make(chan struct{})
	go func() {
		watchSettings(ctx, db, &controls{mcp: mcp})
		close(watched)
	}()
	waitFor(t, "the MCP started at the start", true, mcp)
	first := mcp.server

	restart := func(payload string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, "SELECT pg_notify(?, ?)", restartserver.Channel, payload); err != nil {
			t.Fatal(err)
		}
	}
	restart("something else")
	time.Sleep(200 * time.Millisecond)
	if mcp.server != first {
		t.Fatal("an unknown order restarted the MCP")
	}

	process := restartserver.Process(ctx, db, restartserver.MCP)
	process.Run()
	if process.HasErr() {
		t.Fatalf("restart: %v", process.GetErr())
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		mcp.mu.Lock()
		restarted := mcp.server != nil && mcp.server != first
		mcp.mu.Unlock()
		if restarted {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the MCP was not restarted within 10 s")
		}
		time.Sleep(10 * time.Millisecond)
	}

	setMcp(t, ctx, db, false)
	waitFor(t, "the MCP stopped by mcp_enabled false", false, mcp)
	process = restartserver.Process(ctx, db, restartserver.MCP)
	process.Run()
	time.Sleep(200 * time.Millisecond)
	if mcp.running() {
		t.Fatal("a restart started an MCP that mcp_enabled turned off")
	}

	cancel()
	<-watched
}

// The API restarts with a new server; the web app follows web_enabled only when there is a --web folder, and each
// change of it is told.
func TestControls(t *testing.T) {
	mcp, _ := newSwitch(":8081")
	api, _ := newSwitch(":8080")
	c := &controls{mcp: mcp, api: api, hasWeb: true}
	changes := 0
	c.changed = func() { changes++ }

	api.set(true)
	first := api.server
	c.restart(restartserver.API)
	if !api.running() || api.server == first {
		t.Fatal("the API did not restart with a new server")
	}
	c.restart("something else")
	if !api.running() {
		t.Fatal("an unknown order stopped the API")
	}

	c.apply(domain.ServerSettings{WebEnabled: true})
	c.apply(domain.ServerSettings{WebEnabled: true})
	if !c.web.Load() || changes != 1 {
		t.Fatalf("web = %t after %d changes, want on after one", c.web.Load(), changes)
	}
	c.apply(domain.ServerSettings{WebEnabled: false})
	if c.web.Load() || changes != 2 {
		t.Fatalf("web = %t after %d changes, want off after two", c.web.Load(), changes)
	}
	c.hasWeb = false
	c.apply(domain.ServerSettings{WebEnabled: true})
	if c.web.Load() {
		t.Fatal("the web app is on with no --web folder")
	}
	api.set(false)
}
