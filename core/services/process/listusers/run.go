package listusers

import (
	"context"
	"time"

	plumprimitive "github.com/cyril-fl/plum/primitive"
	"github.com/cyril-fl/tide/core/domain"
	"github.com/cyril-fl/tide/core/services/process/createsession"
	"github.com/uptrace/bun"
)

// Row is an account as the server's admin sees it.
type Row struct {
	Name      string    `json:"name"`
	Admin     bool      `json:"admin"`
	Plan      string    `json:"plan"`
	Disabled  bool      `json:"disabled"`
	CreatedAt time.Time `json:"created_at"`
	// LastActive is the latest use of a session or an API token the base still holds, zero when it holds none: an
	// expired session is purged, so a long-gone account has none.
	LastActive time.Time `json:"last_active,omitzero"`
	Notes      int       `json:"notes"`    // live notes, the trash left out
	Sessions   int       `json:"sessions"` // sessions not expired
	Tokens     int       `json:"tokens"`   // API, CLI and OAuth tokens not expired
}

type run struct {
	plumprimitive.Process
	cache

	ctx context.Context
	db  bun.IDB // *bun.DB or bun.Tx: tests run inside a rolled-back transaction
}

type cache struct {
	rows []Row
}

// Process lists every account of the base, the oldest first: for the server's admin, not for an account of ctx.
func Process(ctx context.Context, db bun.IDB) *run {
	return &run{
		ctx: ctx,
		db:  db,
	}
}

func (p *run) Run() {
	p.loadRows()
}

// Getters & Setters

func (p *run) GetResult() []Row {
	return p.cache.rows
}

// Methods

// loadRows counts in subqueries, so no join multiplies another's rows. A session's expiry is its last use plus its
// lifetime (readsession starts it again at each use).
func (p *run) loadRows() {
	var rows []Row
	err := p.db.NewRaw(`
		SELECT u.name, u.admin, u.plan, u.disabled, u.created_at,
			(SELECT count(*) FROM items AS i WHERE i.user_id = u.id AND i.kind = ? AND i.deleted_at IS NULL) AS notes,
			(SELECT count(*) FROM sessions AS s WHERE s.user_id = u.id AND s.expires_at > current_timestamp) AS sessions,
			(SELECT count(*) FROM api_tokens AS t WHERE t.user_id = u.id AND (t.expires_at IS NULL OR t.expires_at > current_timestamp)) AS tokens,
			greatest(
				(SELECT max(s.expires_at) FROM sessions AS s WHERE s.user_id = u.id) - make_interval(secs => ?),
				(SELECT max(t.last_used_at) FROM api_tokens AS t WHERE t.user_id = u.id)
			) AS last_active
		FROM users AS u ORDER BY u.created_at, u.name`,
		domain.NOTE, createsession.Lifetime.Seconds()).
		Scan(p.ctx, &rows)
	p.cache.rows = append([]Row{}, rows...)
	p.SetErr(err)
}
