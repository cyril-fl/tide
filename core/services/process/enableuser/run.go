package enableuser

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

type run struct {
	plumprimitive.Process

	ctx  context.Context
	db   bun.IDB // *bun.DB or bun.Tx: tests run inside a rolled-back transaction
	name string
}

// Process enables an account by name again after disableuser: it logs in, and its sessions and tokens that did not
// expire work again. Enabling an enabled account does nothing.
func Process(ctx context.Context, db bun.IDB, name string) *run {
	return &run{
		ctx:  ctx,
		db:   db,
		name: strings.TrimSpace(name),
	}
}

func (p *run) Run() {
	var id string
	err := p.db.NewUpdate().Model((*domain.User)(nil)).Set("disabled = false").
		Where("lower(name) = lower(?)", p.name).Returning("id").Scan(p.ctx, &id)
	if errors.Is(err, sql.ErrNoRows) {
		err = fmt.Errorf("%w: %q", ErrNotFound, p.name)
	}
	p.SetErr(err)
}
