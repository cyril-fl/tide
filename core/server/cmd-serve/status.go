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

// publish writes the row with a heartbeat of now.
func (s *statusPublisher) publish(ctx context.Context) error {
	status := s.status
	status.MCPAddr = s.mcp.publishedAddr()
	process := writeserverstatus.Process(ctx, s.db, status)
	process.Run()
	return process.GetErr()
}

// beat is publish for the ticker and the MCP's changes, where a failure is only logged: the next one tries again.
func (s *statusPublisher) beat(ctx context.Context) {
	if err := s.publish(ctx); err != nil && ctx.Err() == nil {
		log.Printf("publish the server status: %v", err)
	}
}
