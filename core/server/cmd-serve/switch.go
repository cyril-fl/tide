package cmdserve

import (
	"context"
	"errors"
	"log"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/process/editserversettings"
	"github.com/cyril-fl/tide/v2/core/services/process/readserversettings"
	"github.com/cyril-fl/tide/v2/core/services/process/restartserver"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/driver/pgdriver"
)

// listenRetry is the wait before the settings' listener tries again; a var for the tests.
var listenRetry = 5 * time.Second

// serverSwitch starts and stops one HTTP server of serve: the MCP as the mcp_enabled setting changes, the API once at
// the start and again when the admin restarts it.
type serverSwitch struct {
	name   string              // for the logs: MCP or API
	addr   string              // where it listens once started; empty, it cannot be
	build  func() *http.Server // a new server each start: a shut down http.Server cannot serve again
	failed chan<- error        // the ListenAndServe of a started server that failed (not by being stopped)

	published string // the address the server status shows while it runs
	changed   func() // called once it started or stopped, to publish it; nil when nothing follows

	mu     sync.Mutex
	server *http.Server // nil while stopped
	warned bool
}

// set starts or stops the server, doing nothing when it already is as asked, and tells changed when it did.
func (s *serverSwitch) set(enabled bool) {
	if s.apply(enabled) && s.changed != nil {
		s.changed()
	}
}

// apply is set under the lock; it tells whether the server started or stopped.
func (s *serverSwitch) apply(enabled bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	switch {
	case enabled && s.addr == "":
		if !s.warned {
			log.Printf("%s enabled but its address is empty: it stays off", s.name)
			s.warned = true
		}
	case enabled && s.server == nil:
		server := s.build()
		s.server = server
		go func() {
			if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
				s.failed <- err
			}
		}()
		log.Printf("%s started on %s", s.name, s.addr)
		return true
	case !enabled && s.server != nil:
		// Not the serve ctx: it may be canceled already, and the requests in progress need time to finish.
		ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := s.server.Shutdown(ctx); err != nil {
			report("stop the %s: %v", s.name, err)
		}
		s.server = nil
		log.Printf("%s stopped", s.name)
		return true
	}
	return false
}

// restart stops the server and starts it again.
func (s *serverSwitch) restart() {
	s.set(false)
	s.set(true)
}

// publishedAddr is where the server is reached while it runs, empty while stopped.
func (s *serverSwitch) publishedAddr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.server == nil {
		return ""
	}
	return s.published
}

// listenAddr is where the server listens while it runs, empty while stopped.
func (s *serverSwitch) listenAddr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.server == nil {
		return ""
	}
	return s.addr
}

// controls are what the settings and the admin's orders change in a running serve. api is nil in the tests that only
// watch the MCP.
type controls struct {
	mcp, api *serverSwitch
	web      atomic.Bool // the web app is served: web_enabled, with a --web folder
	hasWeb   bool        // --web is set
	changed  func()      // called when web turns on or off, to publish it; nil when nothing follows
}

// apply follows the settings: the MCP and the web app.
func (c *controls) apply(settings domain.ServerSettings) {
	on := c.hasWeb && settings.WebEnabled
	if c.web.Swap(on) != on && c.changed != nil {
		c.changed()
	}
	c.mcp.set(settings.McpEnabled)
}

// restart does an order of restartserver. The MCP is only stopped: the reading of the settings that follows starts it
// again when mcp_enabled is on.
func (c *controls) restart(part string) {
	switch {
	case part == restartserver.MCP:
		c.mcp.set(false)
	case part == restartserver.API && c.api != nil:
		c.api.restart()
	}
}

// reread applies the settings of the base.
func (c *controls) reread(ctx context.Context, db bun.IDB) {
	settings := readserversettings.Process(ctx, db, nil)
	settings.Run()
	if settings.HasErr() {
		if ctx.Err() == nil {
			report("read the server settings: %v", settings.GetErr())
		}
		return
	}
	c.apply(settings.GetResult())
}

// watchSettings applies the settings and the orders of restartserver until ctx ends, with no polling: Postgres tells
// it, through the notifications editserversettings and restartserver send. A notification sent while the listener is
// cut is lost, so the row is also read once listening, at the start and after each reconnection, and after each order.
func watchSettings(ctx context.Context, db *bun.DB, c *controls) {
	listener := pgdriver.NewListener(db)
	// Receive does not return on ctx, closing the listener does.
	go func() {
		<-ctx.Done()
		listener.Close()
	}()

	for ctx.Err() == nil {
		err := listener.Listen(ctx, editserversettings.Channel, restartserver.Channel)
		if err != nil && ctx.Err() == nil {
			report("listen to the server settings: %v", err)
		}
		for err == nil {
			c.reread(ctx, db)
			var channel, payload string
			channel, payload, err = listener.Receive(ctx)
			if err == nil && channel == restartserver.Channel {
				c.restart(payload)
			}
		}

		select {
		case <-ctx.Done():
		case <-time.After(listenRetry):
		}
	}
}
