package editserversettings

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	plumprimitive "github.com/cyril-fl/plum/primitive"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/process/readserversettings"
	"github.com/uptrace/bun"
)

// Channel is the Postgres channel notified when the settings change: serve listens on it.
const Channel = "server_settings"

var (
	ErrUnknownKey         = errors.New("the key must be one of mcp_enabled, web_enabled, add_user_mode, cli_token_lifetime, inactive_accounts")
	ErrInvalidBool        = errors.New("mcp_enabled and web_enabled must be true or false")
	ErrNothingToChange    = errors.New("no setting to change")
	ErrInvalidAddUserMode = readserversettings.ErrInvalidAddUserMode
	ErrInvalidLifetime    = readserversettings.ErrInvalidLifetime
	ErrInvalidInactive    = readserversettings.ErrInvalidInactive
)

// Input holds the settings to change: a nil field stays as it is.
type Input struct {
	McpEnabled       *bool
	WebEnabled       *bool
	AddUserMode      *string
	CLITokenLifetime *string
	InactiveAccounts *string
}

// ParseInput makes the Input of `tide-server settings set <key> <value>`.
func ParseInput(key, value string) (Input, error) {
	switch key {
	case "mcp_enabled", "web_enabled":
		enabled, err := strconv.ParseBool(value)
		if err != nil {
			return Input{}, fmt.Errorf("%w: %q", ErrInvalidBool, value)
		}
		if key == "web_enabled" {
			return Input{WebEnabled: &enabled}, nil
		}
		return Input{McpEnabled: &enabled}, nil
	case "add_user_mode":
		return Input{AddUserMode: &value}, nil
	case "cli_token_lifetime":
		return Input{CLITokenLifetime: &value}, nil
	case "inactive_accounts":
		return Input{InactiveAccounts: &value}, nil
	}
	return Input{}, fmt.Errorf("%w: %q", ErrUnknownKey, key)
}

type run struct {
	plumprimitive.Process
	cache

	ctx   context.Context
	db    bun.IDB // *bun.DB (a transaction of its own) or bun.Tx (a savepoint: the notification leaves with the outer commit)
	input Input
}

type cache struct {
	settings domain.ServerSettings
}

// Process changes the settings of the server, creating the row from the defaults when there is none, and notifies
// Channel in the same transaction, so serve hears of it once the change is committed.
func Process(ctx context.Context, db bun.IDB, input Input) *run {
	return &run{
		ctx:   ctx,
		db:    db,
		input: input,
	}
}

func (p *run) Run() {
	p.ensureInput()
	p.saveInTx()
}

// Getters & Setters

func (p *run) GetResult() domain.ServerSettings {
	return p.cache.settings
}

// Methods

func (p *run) ensureInput() {
	if p.input == (Input{}) {
		p.SetErr(ErrNothingToChange)
	}
}

func (p *run) saveInTx() {
	if p.HasErr() {
		return
	}

	p.SetErr(p.db.RunInTx(p.ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		p.loadCurrent(tx)
		p.applyInput()
		p.save(tx)
		p.notify(tx)
		return p.GetErr()
	}))
}

// loadCurrent makes the row from the defaults if there is none, then locks it until the commit: an edit made at the
// same time waits, then reads this one's result instead of overwriting it.
func (p *run) loadCurrent(tx bun.Tx) {
	defaults := readserversettings.Defaults()
	_, err := tx.NewInsert().Model(&defaults).On("CONFLICT (id) DO NOTHING").Exec(p.ctx)
	p.SetErr(err)
	if p.HasErr() {
		return
	}

	p.SetErr(tx.NewSelect().Model(&p.cache.settings).Where("id").For("UPDATE").Scan(p.ctx))
}

func (p *run) applyInput() {
	if p.HasErr() {
		return
	}

	settings := &p.cache.settings
	if p.input.McpEnabled != nil {
		settings.McpEnabled = *p.input.McpEnabled
	}
	if p.input.WebEnabled != nil {
		settings.WebEnabled = *p.input.WebEnabled
	}
	if p.input.AddUserMode != nil {
		settings.AddUserMode = *p.input.AddUserMode
	}
	if p.input.CLITokenLifetime != nil {
		settings.CLITokenLifetime = *p.input.CLITokenLifetime
	}
	if p.input.InactiveAccounts != nil {
		settings.InactiveAccounts = *p.input.InactiveAccounts
	}
	p.SetErr(readserversettings.Check(*settings))
}

func (p *run) save(tx bun.Tx) {
	if p.HasErr() {
		return
	}

	_, err := tx.NewUpdate().Model(&p.cache.settings).Column("mcp_enabled", "web_enabled", "add_user_mode", "cli_token_lifetime", "inactive_accounts").Where("id").Exec(p.ctx)
	p.SetErr(err)
}

func (p *run) notify(tx bun.Tx) {
	if p.HasErr() {
		return
	}

	_, err := tx.ExecContext(p.ctx, "SELECT pg_notify(?, '')", Channel)
	p.SetErr(err)
}
