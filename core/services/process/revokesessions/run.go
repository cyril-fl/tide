package revokesessions

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	plumprimitive "github.com/cyril-fl/plum/primitive"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/uptrace/bun"
)

var ErrNotFound = errors.New("account not found")

// Result is what was deleted.
type Result struct {
	Sessions int64
	Tokens   int64
}

type run struct {
	plumprimitive.Process
	cache

	ctx  context.Context
	db   bun.IDB // *bun.DB or bun.Tx: tests run inside a rolled-back transaction
	name string
}

type cache struct {
	result Result
}

// Process logs an account out of every device by name: all its sessions and all its tokens (API, CLI and OAuth) are
// deleted, those of no other account. Its password and data stay.
func Process(ctx context.Context, db bun.IDB, name string) *run {
	return &run{
		ctx:  ctx,
		db:   db,
		name: strings.TrimSpace(name),
	}
}

func (p *run) Run() {
	p.SetErr(p.db.RunInTx(p.ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var id string
		err := tx.NewSelect().Model((*domain.User)(nil)).Column("id").Where("lower(name) = lower(?)", p.name).Scan(ctx, &id)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: %q", ErrNotFound, p.name)
		}
		if err != nil {
			return err
		}
		if p.cache.result.Sessions, err = deleteRows(ctx, tx, (*domain.Session)(nil), id); err != nil {
			return err
		}
		p.cache.result.Tokens, err = deleteRows(ctx, tx, (*domain.APIToken)(nil), id)
		return err
	}))
}

// Getters & Setters

func (p *run) GetResult() Result {
	return p.cache.result
}

// Helpers

func deleteRows(ctx context.Context, tx bun.Tx, model any, userID string) (int64, error) {
	result, err := tx.NewDelete().Model(model).Where("user_id = ?", userID).Exec(ctx)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
