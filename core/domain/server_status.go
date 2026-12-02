package domain

import (
	"time"

	"github.com/uptrace/bun"
)

const (
	// ServerHeartbeatEvery is how often a running serve refreshes HeartbeatAt.
	ServerHeartbeatEvery = 30 * time.Second
	// ServerStaleAfter is the age of HeartbeatAt past which serve counts as stopped: it missed three beats. The
	// admin's commands and the TUI read it, so they agree.
	ServerStaleAfter = 3 * ServerHeartbeatEvery
)

// ServerStatus is the one row of what the running serve publishes about itself, for tide-server status and the admin's
// TUI, which are other processes: they cannot read its variables. Like ServerSettings it belongs to the server, not to
// an account: ID is always true and a CHECK in createschema keeps the table to that single row. It stays after serve
// stops: StoppedAt (a clean stop) or a stale HeartbeatAt (a crash) is how a reader knows it is no longer running.
type ServerStatus struct {
	bun.BaseModel `bun:"table:server_status,alias:sst" json:"-"`

	ID          bool      `bun:"id,pk" json:"-"`
	Version     string    `bun:",notnull" json:"version"`
	StartedAt   time.Time `bun:",notnull" json:"started_at"`
	HeartbeatAt time.Time `bun:",notnull" json:"heartbeat_at"`
	StoppedAt   time.Time `bun:",nullzero" json:"stopped_at,omitzero"`        // set by a serve that stops cleanly, cleared by the next start
	APIAddr     string    `bun:"api_addr,notnull,default:''" json:"api_addr"` // the published address of the API
	WebAddr     string    `bun:",notnull,default:''" json:"web_addr"`         // the folder of the web app it serves, empty when none
	MCPAddr     string    `bun:"mcp_addr,notnull,default:''" json:"mcp_addr"` // the published address of the MCP while it runs, else empty
}
