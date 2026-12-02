package disableuser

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

var (
	ErrNotFound  = errors.New("account not found")
	ErrLastAdmin = errors.New("the last active admin account cannot be disabled")
)

type run struct {
	plumprimitive.Process

	ctx  context.Context
	db   bun.IDB // *bun.DB or bun.Tx: tests run inside a rolled-back transaction
	name string
}

// Process disables an account by name: it cannot log in, and its sessions and tokens are refused (domain.ErrDisabled),
// its data untouched (enableuser gives it back). The last active admin cannot be: the server would lose its admin.
// Disabling a disabled account does nothing.
func Process(ctx context.Context, db bun.IDB, name string) *run {
	return &run{
		ctx:  ctx,
		db:   db,
		name: strings.TrimSpace(name),
	}
}

func (p *run) Run() {
	p.SetErr(p.db.RunInTx(p.ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var user domain.User
		err := tx.NewSelect().Model(&user).Column("id", "admin", "disabled").Where("lower(name) = lower(?)", p.name).Scan(ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: %q", ErrNotFound, p.name)
		}
		if err != nil {
			return err
		}
		if user.Disabled {
			return nil
		}
		if user.Admin {
			// Locked, so two admins disabled at once cannot both see the other as the one left.
			var others []domain.User
			err = tx.NewSelect().Model(&others).Column("id").Where("admin AND NOT disabled AND id <> ?", user.ID).For("UPDATE").Scan(ctx)
			if err != nil {
				return err
			}
			if len(others) == 0 {
				return ErrLastAdmin
			}
		}
		_, err = tx.NewUpdate().Model((*domain.User)(nil)).Set("disabled = true").Where("id = ?", user.ID).Exec(ctx)
		return err
	}))
}
