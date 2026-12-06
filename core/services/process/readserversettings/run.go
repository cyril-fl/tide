package readserversettings

import (
	"context"
	"database/sql"
	"errors"
	"slices"

	plumprimitive "github.com/cyril-fl/plum/primitive"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/process/createapitoken"
	"github.com/uptrace/bun"
)

var (
	ErrInvalidAddUserMode = errors.New("add_user_mode must be one of invitation, public")
	ErrInvalidLifetime    = errors.New("cli_token_lifetime must be one of 7d, 30d, 90d, 1y, never")
	ErrInvalidInactive    = errors.New("inactive_accounts must be one of never, 90d, 180d, 1y, 2y")
)

// Defaults are the settings of a server that has none yet and is given no initial values.
func Defaults() domain.ServerSettings {
	return domain.ServerSettings{
		ID:               true,
		McpEnabled:       true,
		WebEnabled:       true,
		AddUserMode:      domain.AddUserModes[0],
		CLITokenLifetime: createapitoken.DefaultLifetime,
		InactiveAccounts: domain.InactiveAccounts[0],
	}
}

// Check refuses a value that is not one of the allowed ones (the same checks as the flags of tide-server serve).
func Check(settings domain.ServerSettings) error {
	if !slices.Contains(domain.AddUserModes, settings.AddUserMode) {
		return ErrInvalidAddUserMode
	}
	if _, ok := createapitoken.Lifetimes[settings.CLITokenLifetime]; !ok {
		return ErrInvalidLifetime
	}
	if !slices.Contains(domain.InactiveAccounts, settings.InactiveAccounts) {
		return ErrInvalidInactive
	}
	return nil
}

type run struct {
	plumprimitive.Process
	cache

	ctx     context.Context
	db      bun.IDB // *bun.DB or bun.Tx: tests run inside a rolled-back transaction
	initial *domain.ServerSettings
}

type cache struct {
	found  bool
	result domain.ServerSettings
}

// Process reads the settings of the server. With no row yet: initial (the flags of serve) is checked, stored and read
// back, so two servers starting at once agree on the first one's; a nil initial (the admin's commands) stores nothing
// and gives Defaults(). Once the row exists, initial is ignored.
func Process(ctx context.Context, db bun.IDB, initial *domain.ServerSettings) *run {
	return &run{
		ctx:     ctx,
		db:      db,
		initial: initial,
	}
}

func (p *run) Run() {
	p.loadRow()
	p.insertInitial()
	p.loadRow()
	p.useDefaults()
}

// Getters & Setters

func (p *run) GetResult() domain.ServerSettings {
	return p.cache.result
}

// Methods

// loadRow does nothing once a row is found: the second call only follows an insert.
func (p *run) loadRow() {
	if p.HasErr() || p.cache.found {
		return
	}

	settings := domain.ServerSettings{}
	err := p.db.NewSelect().Model(&settings).Where("id").Scan(p.ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return
	}
	p.SetErr(err)
	p.cache.found = err == nil
	p.cache.result = settings
}

func (p *run) insertInitial() {
	if p.HasErr() || p.cache.found || p.initial == nil {
		return
	}

	settings := *p.initial
	settings.ID = true
	if err := Check(settings); err != nil {
		p.SetErr(err)
		return
	}
	_, err := p.db.NewInsert().Model(&settings).On("CONFLICT (id) DO NOTHING").Exec(p.ctx)
	p.SetErr(err)
}

func (p *run) useDefaults() {
	if p.HasErr() || p.cache.found {
		return
	}

	p.cache.result = Defaults()
}
