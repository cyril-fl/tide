package readapitoken

import (
	"context"
	"database/sql"
	"errors"

	plumprimitive "github.com/cyril-fl/plum/primitive"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/password"
	"github.com/cyril-fl/tide/v2/core/services/process/readsession"
	"github.com/cyril-fl/tide/v2/core/services/secret"
	"github.com/uptrace/bun"
)

type run struct {
	plumprimitive.Process
	cache

	ctx   context.Context
	db    bun.IDB // *bun.DB or bun.Tx: tests run inside a rolled-back transaction
	token string
}

type cache struct {
	user     domain.User
	readOnly bool
	kind     string
	oauth    bool
}

// Process finds the account of an API token that has not expired, and notes the use (last_used_at), at most once per domain.SeenEvery. The token of an
// OAuth connection is its access token: an hour only (AccessExpiresAt), then the client refreshes it.
// It loads the key of the account: its notes open from then on. An unknown, revoked or expired token is
// readsession.ErrNoSession, the same 401 as a session; a disabled account is domain.ErrDisabled, also 401.
func Process(ctx context.Context, db bun.IDB, token string) *run {
	return &run{
		ctx:   ctx,
		db:    db,
		token: token,
	}
}

func (p *run) Run() {
	err := p.db.NewRaw(`
		WITH token AS (
			UPDATE api_tokens SET last_used_at = CASE
				WHEN last_used_at IS NULL OR last_used_at < current_timestamp - make_interval(secs => ?) THEN current_timestamp ELSE last_used_at END
			WHERE token_hash = ? AND (expires_at IS NULL OR expires_at > current_timestamp)
				AND (access_expires_at IS NULL OR access_expires_at > current_timestamp)
			RETURNING user_id, read_only, kind, oauth
		)
		SELECT u.id, u.name, u.created_at, u.disabled, token.read_only, token.kind, token.oauth FROM users AS u JOIN token ON token.user_id = u.id`,
		domain.SeenEvery.Seconds(), password.TokenHash(p.token)).
		Scan(p.ctx, &p.cache.user.ID, &p.cache.user.Name, &p.cache.user.CreatedAt, &p.cache.user.Disabled, &p.cache.readOnly, &p.cache.kind, &p.cache.oauth)
	if errors.Is(err, sql.ErrNoRows) {
		err = readsession.ErrNoSession
	}
	if err == nil && p.cache.user.Disabled {
		err = domain.ErrDisabled
	}
	if err == nil {
		err = secret.Load(p.ctx, p.db, p.cache.user.ID)
	}
	p.SetErr(err)
}

// Getters & Setters

func (p *run) GetResult() domain.User {
	return p.cache.user
}

// GetReadOnly tells a read-only token: auth refuses it every change.
func (p *run) GetReadOnly() bool {
	return p.cache.readOnly
}

// GetOAuth tells the token of an OAuth connection: the MCP over HTTP.
func (p *run) GetOAuth() bool {
	return p.cache.oauth
}

// GetKind is domain.TokenAPI, or domain.TokenCLI for the CLI's login: auth lets that one manage the account.
func (p *run) GetKind() string {
	return p.cache.kind
}
