package restartserver

import (
	"context"
	"errors"

	plumprimitive "github.com/cyril-fl/plum/primitive"
	"github.com/uptrace/bun"
)

// Channel is the Postgres channel of the orders to serve, apart from the settings'. MCP and API are its payloads: the
// part of serve to restart.
const (
	Channel = "server_control"
	MCP     = "mcp_restart"
	API     = "api_restart"
)

var ErrUnknownPart = errors.New("the part to restart must be the MCP or the API")

type run struct {
	plumprimitive.Process

	ctx  context.Context
	db   bun.IDB // *bun.DB or bun.Tx: a notification of a transaction leaves with its commit
	part string
}

// Process asks the running serve to stop one of its HTTP servers, part (MCP or API), and start it again in the same
// process: the admin's TUI is another process, it reaches serve through Postgres like the settings do. The MCP comes
// back only if mcp_enabled is on. Nobody hears it when no serve runs, and it is not kept.
func Process(ctx context.Context, db bun.IDB, part string) *run {
	return &run{
		ctx:  ctx,
		db:   db,
		part: part,
	}
}

func (p *run) Run() {
	p.ensurePart()
	p.notify()
}

// Methods

func (p *run) ensurePart() {
	if p.part != MCP && p.part != API {
		p.SetErr(ErrUnknownPart)
	}
}

func (p *run) notify() {
	if p.HasErr() {
		return
	}

	_, err := p.db.ExecContext(p.ctx, "SELECT pg_notify(?, ?)", Channel, p.part)
	p.SetErr(err)
}
