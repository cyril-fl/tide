package writeserverstatus

import (
	"context"
	"time"

	plumprimitive "github.com/cyril-fl/plum/primitive"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/uptrace/bun"
)

type run struct {
	plumprimitive.Process

	ctx    context.Context
	db     bun.IDB // *bun.DB or bun.Tx: tests run inside a rolled-back transaction
	status domain.ServerStatus
}

// Process publishes the status of the running serve: it creates the single row, or replaces it, so the start and each
// heartbeat are the same call. A zero HeartbeatAt is now. CleanedAt is left as it is: Cleanup writes it.
func Process(ctx context.Context, db bun.IDB, status domain.ServerStatus) *run {
	return &run{
		ctx:    ctx,
		db:     db,
		status: status,
	}
}

func (p *run) Run() {
	p.makeStatus()
	p.saveStatus()
}

// Methods

func (p *run) makeStatus() {
	p.status.ID = true
	if p.status.HeartbeatAt.IsZero() {
		p.status.HeartbeatAt = time.Now()
	}
}

func (p *run) saveStatus() {
	if p.HasErr() {
		return
	}

	_, err := p.db.NewInsert().Model(&p.status).
		On("CONFLICT (id) DO UPDATE").
		Set("version = EXCLUDED.version").
		Set("started_at = EXCLUDED.started_at").
		Set("heartbeat_at = EXCLUDED.heartbeat_at").
		Set("stopped_at = EXCLUDED.stopped_at").
		Set("api_addr = EXCLUDED.api_addr").
		Set("web_addr = EXCLUDED.web_addr").
		Set("mcp_addr = EXCLUDED.mcp_addr").
		Set("api_listen = EXCLUDED.api_listen").
		Set("mcp_listen = EXCLUDED.mcp_listen").
		Set("web_on = EXCLUDED.web_on").
		Set("errors = EXCLUDED.errors").
		Exec(p.ctx)
	p.SetErr(err)
}
