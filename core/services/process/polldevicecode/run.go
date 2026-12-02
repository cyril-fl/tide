package polldevicecode

import (
	"context"
	"database/sql"
	"errors"

	plumprimitive "github.com/cyril-fl/plum/primitive"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/activity"
	"github.com/cyril-fl/tide/v2/core/services/password"
	"github.com/cyril-fl/tide/v2/core/services/process/createapitoken"
	"github.com/cyril-fl/tide/v2/core/services/process/createdevicecode"
	"github.com/cyril-fl/tide/v2/core/services/process/readserversettings"
	"github.com/cyril-fl/tide/v2/core/services/secret"
	"github.com/uptrace/bun"
)

// The answers of a poll before the token, RFC 8628 §3.5: their text is the code the CLI switches on.
var (
	ErrPending  = errors.New("authorization_pending")
	ErrSlowDown = errors.New("slow_down")
	ErrDenied   = errors.New("access_denied")
	// ErrExpired is a code expired, unknown or already exchanged: the CLI starts the login again.
	ErrExpired = errors.New("expired_token")
)

type Input struct {
	DeviceCode string `json:"device_code"`
}

type run struct {
	plumprimitive.Process
	cache

	ctx   context.Context
	db    bun.IDB // *bun.DB or bun.Tx: tests run inside a rolled-back transaction
	input Input
}

type cache struct {
	userID  string
	name    string
	denied  bool
	expired bool
	tooSoon bool
	result  createapitoken.Result
}

// Process answers a poll of the CLI: once the account allowed its code, a token of the CLI (domain.TokenCLI) for that
// account, and the code is gone; before, one of the sentinel errors.
func Process(ctx context.Context, db bun.IDB, input Input) *run {
	return &run{
		ctx:   ctx,
		db:    db,
		input: input,
	}
}

func (p *run) Run() {
	p.loadCode()
	p.ensureAllowed()
	p.ensureEnabled()
	p.claimCode()
	p.createToken()
}

// Getters & Setters

// GetResult is the new token, shown once: the CLI keeps it.
func (p *run) GetResult() createapitoken.Result {
	return p.cache.result
}

// Methods

// loadCode reads the code and marks it polled now, in one statement: two polls sent at once see each other.
// Its interval is one second short of createdevicecode.Interval: a CLI that waits exactly that long is never told off.
func (p *run) loadCode() {
	err := p.db.NewRaw(`
		UPDATE device_codes AS dc SET polled_at = current_timestamp
		FROM (SELECT code_hash, polled_at FROM device_codes WHERE code_hash = ? FOR UPDATE) AS old
		WHERE dc.code_hash = old.code_hash
		RETURNING coalesce(dc.user_id::text, ''), dc.name, dc.denied, dc.expires_at <= current_timestamp,
			coalesce(old.polled_at > current_timestamp - make_interval(secs => ?), false)`,
		password.TokenHash(p.input.DeviceCode), (createdevicecode.Interval.Seconds()-1)).
		Scan(p.ctx, &p.cache.userID, &p.cache.name, &p.cache.denied, &p.cache.expired, &p.cache.tooSoon)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrExpired
	}
	p.SetErr(err)
}

func (p *run) ensureAllowed() {
	if p.HasErr() {
		return
	}

	switch {
	case p.cache.expired:
		p.SetErr(ErrExpired)
	case p.cache.tooSoon:
		p.SetErr(ErrSlowDown)
	case p.cache.denied:
		p.SetErr(ErrDenied)
	case p.cache.userID == "":
		p.SetErr(ErrPending)
	}
}

// ensureEnabled refuses a code allowed by an account disabled since: the token would be refused anyway.
func (p *run) ensureEnabled() {
	if p.HasErr() {
		return
	}

	p.SetErr(domain.EnsureEnabled(p.ctx, p.db, p.cache.userID))
}

// claimCode deletes the code: it gives one token only, a poll sent at the same time finds nothing.
func (p *run) claimCode() {
	if p.HasErr() {
		return
	}

	result, err := p.db.NewDelete().Model((*domain.DeviceCode)(nil)).
		Where("code_hash = ? AND user_id IS NOT NULL", password.TokenHash(p.input.DeviceCode)).Exec(p.ctx)
	if err == nil {
		var claimed int64
		if claimed, err = result.RowsAffected(); err == nil && claimed == 0 {
			err = ErrExpired
		}
	}
	p.SetErr(err)
}

// createToken seals the name with the account's key, loaded here: the poll comes without a session.
func (p *run) createToken() {
	if p.HasErr() {
		return
	}
	if err := secret.Load(p.ctx, p.db, p.cache.userID); err != nil {
		p.SetErr(err)
		return
	}

	ctx := activity.WithSource(domain.WithUser(p.ctx, p.cache.userID), activity.CLI)
	// The token lasts the server's cli_token_lifetime of now: an admin changes it without a restart.
	settings := readserversettings.Process(ctx, p.db, nil)
	settings.Run()
	if settings.HasErr() {
		p.SetErr(settings.GetErr())
		return
	}
	process := createapitoken.Process(ctx, p.db, createapitoken.Input{Name: p.cache.name, ExpiresIn: settings.GetResult().CLITokenLifetime, Kind: domain.TokenCLI})
	process.Run()

	p.cache.result = process.GetResult()
	p.SetErr(process.GetErr())
}
