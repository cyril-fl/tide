package domain

import "github.com/uptrace/bun"

// ServerSettings is the one row of what an admin changes on a running server (tide-server settings). It belongs to the
// server, not to an account: no user_id, so the account filter of the other tables does not apply. ID is always true,
// a CHECK in createschema keeps the table to that single row. The values are checked by the processes
// readserversettings and editserversettings, not here: the lifetimes live in createapitoken, which imports domain.
type ServerSettings struct {
	bun.BaseModel `bun:"table:server_settings,alias:ss" json:"-"`

	ID               bool   `bun:"id,pk" json:"-"`
	McpEnabled       bool   `bun:"mcp_enabled,notnull" json:"mcp_enabled"`
	WebEnabled       bool   `bun:"web_enabled,notnull,default:true" json:"web_enabled"`                // serve serves its --web folder
	AddUserMode      string `bun:"add_user_mode,notnull,default:'invitation'" json:"add_user_mode"`    // one of AddUserModes
	CLITokenLifetime string `bun:"cli_token_lifetime,notnull,default:'90d'" json:"cli_token_lifetime"` // a key of createapitoken.Lifetimes
	InactiveAccounts string `bun:"inactive_accounts,notnull,default:'never'" json:"inactive_accounts"` // one of InactiveAccounts
}

// InactiveAccounts are the values of the inactive_accounts setting, in the order the admin cycles through them: how
// long an account goes unused before purgeinactive deletes it, never by default (a server of one, at home).
var InactiveAccounts = []string{"never", "90d", "180d", "1y", "2y"}

// InactiveDays is the days of an InactiveAccounts value, 0 for never.
var InactiveDays = map[string]int{"never": 0, "90d": 90, "180d": 180, "1y": 365, "2y": 730}
