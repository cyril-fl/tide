package purgeinactive

import (
	"context"
	"errors"
	"fmt"

	plumprimitive "github.com/cyril-fl/plum/primitive"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/process/deleteuser"
	"github.com/cyril-fl/tide/v2/core/services/process/readserversettings"
	"github.com/cyril-fl/tide/v2/core/services/silo"
	"github.com/uptrace/bun"
)

type run struct {
	plumprimitive.Process
	cache

	ctx   context.Context
	db    bun.IDB // *bun.DB or bun.Tx: tests run inside a rolled-back transaction
	store silo.Store
}

type cache struct {
	days   int
	ids    []string
	purged int
}

// Process deletes, with all their data, the accounts unused for longer than the inactive_accounts setting (#310):
// no login, request, token use or recorded action since. Never an admin; nothing when the setting is never.
// TODO: no notice before the deletion, Tide has no email (#318).
func Process(ctx context.Context, db bun.IDB, store silo.Store) *run {
	return &run{
		ctx:   ctx,
		db:    db,
		store: store,
	}
}

func (p *run) Run() {
	p.loadSetting()
	p.loadInactive()
	p.deleteAccounts()
}

// Getters & Setters

// GetResult returns how many accounts were deleted.
func (p *run) GetResult() int {
	return p.cache.purged
}

// Methods

func (p *run) loadSetting() {
	process := readserversettings.Process(p.ctx, p.db, nil)
	process.Run()
	p.cache.days = domain.InactiveDays[process.GetResult().InactiveAccounts]
	p.SetErr(process.GetErr())
}

// loadInactive takes the latest sign of life of each account; greatest skips the NULLs of what it never had.
func (p *run) loadInactive() {
	if p.HasErr() || p.cache.days == 0 {
		return
	}

	p.SetErr(p.db.NewSelect().TableExpr("users AS u").Column("u.id").
		Where("NOT u.admin").
		Where(`greatest(u.created_at, u.updated_at, u.last_seen_at,
			(SELECT max(s.last_seen_at) FROM sessions AS s WHERE s.user_id = u.id),
			(SELECT max(t.last_used_at) FROM api_tokens AS t WHERE t.user_id = u.id),
			(SELECT max(a.at) FROM activities AS a WHERE a.user_id = u.id)
		) < current_timestamp - make_interval(days => ?)`, p.cache.days).
		Scan(p.ctx, &p.cache.ids))
}

// deleteAccounts goes on after a failure: one account stuck must not keep the others.
func (p *run) deleteAccounts() {
	if p.HasErr() {
		return
	}

	var errs []error
	for _, id := range p.cache.ids {
		process := deleteuser.Process(p.ctx, p.db, p.store, id)
		process.Run()
		if process.HasErr() {
			errs = append(errs, fmt.Errorf("account %s: %w", id, process.GetErr()))
			continue
		}
		p.cache.purged++
	}
	p.SetErr(errors.Join(errs...))
}
