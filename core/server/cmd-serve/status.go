package cmdserve

import (
	"context"
	"log"
	"time"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/process/writeserverstatus"
	"github.com/uptrace/bun"
)

// statusPublisher writes the status of this serve in the base, for tide-server status and the admin's TUI: at the
// start, at each heartbeat and each time the MCP or the web app starts or stops.
type statusPublisher struct {
	db       bun.IDB
	controls *controls
	status   domain.ServerStatus // what does not change while serve runs
}

func newStatusPublisher(db bun.IDB, controls *controls, opts options, version string) *statusPublisher {
	return &statusPublisher{db: db, controls: controls, status: domain.ServerStatus{
		Version:   version,
		StartedAt: time.Now(),
		APIAddr:   opts.published,
		APIListen: opts.addr,
		WebAddr:   opts.web,
	}}
}

// startStatus publishes the row, then keeps it: on its own ticker (the hourly cleanup is too slow to tell a stopped
// serve) and each time the MCP or the web app starts or stops.
func startStatus(ctx context.Context, db bun.IDB, controls *controls, opts options, version string) (*statusPublisher, error) {
	status := newStatusPublisher(db, controls, opts, version)
	if err := status.publish(ctx); err != nil {
		return nil, err
	}
	changed := func() { status.beat(ctx) }
	controls.mcp.changed, controls.changed = changed, changed
	go every(ctx, domain.ServerHeartbeatEvery, func() { status.beat(ctx) })
	return status, nil
}

// now is the row as serve is at this moment.
func (s *statusPublisher) now() domain.ServerStatus {
	status := s.status
	status.MCPAddr = s.controls.mcp.publishedAddr()
	status.MCPListen = s.controls.mcp.listenAddr()
	status.WebOn = s.controls.web.Load()
	status.Errors = recent.list()
	return status
}

// publish writes the row with a heartbeat of now.
func (s *statusPublisher) publish(ctx context.Context) error {
	status := s.now()
	process := writeserverstatus.Process(ctx, s.db, status)
	process.Run()
	return process.GetErr()
}

// stop marks the row stopped, so a reader need not wait for the heartbeat to go stale. Not the serve ctx: it is
// canceled by then.
func (s *statusPublisher) stop() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	status := s.now()
	status.StoppedAt = time.Now()
	process := writeserverstatus.Process(ctx, s.db, status)
	process.Run()
	if process.HasErr() {
		log.Printf("publish the server status: %v", process.GetErr())
	}
}

// beat is publish for the ticker and the MCP's changes, where a failure is only logged: the next one tries again.
func (s *statusPublisher) beat(ctx context.Context) {
	if err := s.publish(ctx); err != nil && ctx.Err() == nil {
		report("publish the server status: %v", err)
	}
}
