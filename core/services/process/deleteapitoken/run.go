package deleteapitoken

import (
	"context"
	"errors"

	plumprimitive "github.com/cyril-fl/plum/primitive"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/activity"
	"github.com/uptrace/bun"
)

var ErrNotFound = errors.New("no API token with this id")

type run struct {
	plumprimitive.Process

	ctx context.Context
	db  bun.IDB // *bun.DB or bun.Tx: tests run inside a rolled-back transaction
	id  string
}

// Process revokes an API token of the account of ctx: it stops working at once.
func Process(ctx context.Context, db bun.IDB, id string) *run {
	return &run{
		ctx: ctx,
		db:  db,
		id:  id,
	}
}

func (p *run) Run() {
	p.SetErr(p.db.RunInTx(p.ctx, nil, func(_ context.Context, tx bun.Tx) error {
		var gone []domain.APIToken
		err := tx.NewDelete().Model(&gone).Where("id = ? AND user_id = ?", p.id, domain.UserID(p.ctx)).Returning("name").Scan(p.ctx)
		if err == nil && len(gone) == 0 {
			err = ErrNotFound
		}
		if err != nil {
			return err
		}
		return activity.Write(p.ctx, tx, activity.Entry{Kind: activity.TokenDeleted, Title: string(gone[0].Name)})
	}))
}
