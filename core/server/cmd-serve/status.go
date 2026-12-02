package cmdserve

import (
	"context"
	"log"
	"time"

	"github.com/cyril-fl/tide/core/domain"
	"github.com/cyril-fl/tide/core/services/process/writeserverstatus"
	"github.com/uptrace/bun"
)

// statusPublisher writes the status of this serve in the base, for tide-server status and the admin's TUI: at the
// start, at each heartbeat and each time the MCP starts or stops.
type statusPublisher struct {
	db     bun.IDB
	mcp    *mcpSwitch
	status domain.ServerStatus // what does not change while serve runs
}

func newStatusPublisher(db bun.IDB, mcp *mcpSwitch, opts options, version string) *statusPublisher {
	return &statusPublisher{db: db, mcp: mcp, status: domain.ServerStatus{
		Version:   version,
		StartedAt: time.Now(),
		APIAddr:   opts.published,
		WebAddr:   opts.web,
	}}
}

// startStatus publishes the row, then keeps it: on its own ticker (the hourly cleanup is too slow to tell a stopped
// serve) and each time the MCP starts or stops.
func startStatus(ctx context.Context, db bun.IDB, mcp *mcpSwitch, opts options, version string) (*statusPublisher, error) {
	status := newStatusPublisher(db, mcp, opts, version)
	if err := status.publish(ctx); err != nil {
		return nil, err
	}
	mcp.changed = func() { status.beat(ctx) }
	go every(ctx, domain.ServerHeartbeatEvery, func() { status.beat(ctx) })
	return status, nil
}

// publish writes the row with a heartbeat of now.
func (s *statusPublisher) publish(ctx context.Context) error {
	status := s.status
	status.MCPAddr = s.mcp.publishedAddr()
	process := writeserverstatus.Process(ctx, s.db, status)
	process.Run()
	return process.GetErr()
}

// stop marks the row stopped, so a reader need not wait for the heartbeat to go stale. Not the serve ctx: it is
// canceled by then.
func (s *statusPublisher) stop() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	status := s.status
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
		log.Printf("publish the server status: %v", err)
	}
}
