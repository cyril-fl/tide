package cmdserve

import (
	"context"
	"errors"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/cyril-fl/tide/core/services/process/editserversettings"
	"github.com/cyril-fl/tide/core/services/process/readserversettings"
	"github.com/cyril-fl/tide/core/services/process/restartmcp"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/driver/pgdriver"
)

// listenRetry is the wait before the settings' listener tries again; a var for the tests.
var listenRetry = 5 * time.Second

// mcpSwitch starts and stops the MCP server as the mcp_enabled setting changes.
type mcpSwitch struct {
	addr   string              // --mcp-addr: where the MCP listens once enabled; empty, it cannot be
	build  func() *http.Server // a new server each start: a shut down http.Server cannot serve again
	failed chan<- error        // the ListenAndServe of a started MCP that failed (not by being stopped)

	published string // --mcp-published: the address the server status shows while it runs
	changed   func() // called once the MCP started or stopped, to publish it; nil when nothing follows

	mu     sync.Mutex
	server *http.Server // nil while stopped
	warned bool
}

// set starts or stops the MCP, doing nothing when it already is as asked, and tells changed when it did.
func (m *mcpSwitch) set(enabled bool) {
	if m.apply(enabled) && m.changed != nil {
		m.changed()
	}
}

// apply is set under the lock; it tells whether the MCP started or stopped.
func (m *mcpSwitch) apply(enabled bool) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	switch {
	case enabled && m.addr == "":
		if !m.warned {
			log.Print("mcp_enabled is on but --mcp-addr is empty: the MCP stays off")
			m.warned = true
		}
	case enabled && m.server == nil:
		server := m.build()
		m.server = server
		go func() {
			if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
				m.failed <- err
			}
		}()
		log.Printf("MCP started on %s/mcp, with its OAuth", m.addr)
		return true
	case !enabled && m.server != nil:
		// Not the serve ctx: it may be canceled already, and the requests in progress need time to finish.
		ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := m.server.Shutdown(ctx); err != nil {
			log.Printf("stop the MCP: %v", err)
		}
		m.server = nil
		log.Print("MCP stopped")
		return true
	}
	return false
}

// publishedAddr is where the MCP is reached while it runs, empty while stopped.
func (m *mcpSwitch) publishedAddr() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.server == nil {
		return ""
	}
	return m.published
}

// reread applies the mcp_enabled of the base.
func (m *mcpSwitch) reread(ctx context.Context, db bun.IDB) {
	settings := readserversettings.Process(ctx, db, nil)
	settings.Run()
	if settings.HasErr() {
		if ctx.Err() == nil {
			log.Printf("read the server settings: %v", settings.GetErr())
		}
		return
	}
	m.set(settings.GetResult().McpEnabled)
}

// watchSettings applies mcp_enabled until ctx ends, with no polling: Postgres tells it, through the notification
// editserversettings sends. A notification sent while the listener is cut is lost, so the row is also read once
// listening, at the start and after each reconnection. The order of restartmcp stops the MCP, which the reading that
// follows starts again when mcp_enabled is on.
func watchSettings(ctx context.Context, db *bun.DB, mcp *mcpSwitch) {
	listener := pgdriver.NewListener(db)
	// Receive does not return on ctx, closing the listener does.
	go func() {
		<-ctx.Done()
		listener.Close()
	}()

	for ctx.Err() == nil {
		err := listener.Listen(ctx, editserversettings.Channel, restartmcp.Channel)
		if err != nil && ctx.Err() == nil {
			log.Printf("listen to the server settings: %v", err)
		}
		for err == nil {
			mcp.reread(ctx, db)
			var channel, payload string
			channel, payload, err = listener.Receive(ctx)
			if err == nil && channel == restartmcp.Channel && payload == restartmcp.Payload {
				mcp.set(false)
			}
		}

		select {
		case <-ctx.Done():
		case <-time.After(listenRetry):
		}
	}
}
