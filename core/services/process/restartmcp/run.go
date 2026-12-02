package restartmcp

import (
	"context"

	plumprimitive "github.com/cyril-fl/plum/primitive"
	"github.com/uptrace/bun"
)

// Channel is the Postgres channel of the orders to serve, apart from the settings'; Payload is the one that restarts the MCP.
const (
	Channel = "server_control"
	Payload = "mcp_restart"
)

type run struct {
	plumprimitive.Process

	ctx context.Context
	db  bun.IDB // *bun.DB or bun.Tx: a notification of a transaction leaves with its commit
}

// Process asks the running serve to stop its MCP and start it again, whatever mcp_enabled says it does after: the
// admin's TUI is another process, it reaches serve through Postgres like the settings do. Nobody hears it when no
// serve runs, and it is not kept.
func Process(ctx context.Context, db bun.IDB) *run {
	return &run{
		ctx: ctx,
		db:  db,
	}
}

func (p *run) Run() {
	_, err := p.db.ExecContext(p.ctx, "SELECT pg_notify(?, ?)", Channel, Payload)
	p.SetErr(err)
}
