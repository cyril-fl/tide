package purgesessions

import (
	"context"

	plumprimitive "github.com/cyril-fl/plum/primitive"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/uptrace/bun"
)

type run struct {
	plumprimitive.Process
	cache

	ctx context.Context
	db  bun.IDB // *bun.DB or bun.Tx: tests run inside a rolled-back transaction
}

type cache struct {
	purged int64
}

// Process deletes the expired sessions and API tokens of every account: a device that never logs out (cookie cleared,
// device lost) would keep its row, and its token hash, forever. The OAuth codes never exchanged and the login
// throttles a day old go too, and the logins of the CLI never finished.
func Process(ctx context.Context, db bun.IDB) *run {
	return &run{
		ctx: ctx,
		db:  db,
	}
}

func (p *run) Run() {
	p.keepLastSeen("sessions", "last_seen_at")
	p.keepLastSeen("api_tokens", "last_used_at")
	p.purge((*domain.Session)(nil))
	p.purge((*domain.APIToken)(nil))
	p.purge((*domain.OAuthCode)(nil))
	p.purge((*domain.Throttle)(nil))
	p.purge((*domain.DeviceCode)(nil))
}

// Getters & Setters

// GetResult returns how many rows were deleted.
func (p *run) GetResult() int64 {
	return p.cache.purged
}

// Methods

// keepLastSeen copies the last use of the expired rows of table onto their account before purge deletes them (#310).
func (p *run) keepLastSeen(table, column string) {
	if p.HasErr() {
		return
	}

	_, err := p.db.NewRaw(`UPDATE users AS u SET last_seen_at = greatest(u.last_seen_at, e.seen)
		FROM (SELECT user_id, max(?) AS seen FROM ? WHERE expires_at < current_timestamp GROUP BY user_id) AS e
		WHERE u.id = e.user_id AND e.seen IS NOT NULL`, bun.Ident(column), bun.Ident(table)).Exec(p.ctx)
	p.SetErr(err)
}

// purge deletes the expired rows of model; an API token without expires_at never expires.
func (p *run) purge(model any) {
	if p.HasErr() {
		return
	}

	result, err := p.db.NewDelete().Model(model).Where("expires_at < current_timestamp").Exec(p.ctx)
	if err == nil {
		var purged int64
		purged, err = result.RowsAffected()
		p.cache.purged += purged
	}
	p.SetErr(err)
}
