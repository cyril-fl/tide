package deletesession

import (
	"context"

	plumprimitive "github.com/cyril-fl/plum/primitive"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/password"
	"github.com/uptrace/bun"
)

type run struct {
	plumprimitive.Process

	ctx   context.Context
	db    bun.IDB // *bun.DB or bun.Tx: tests run inside a rolled-back transaction
	token string
}

// Process logs a device out: its session is deleted, or the token of the CLI's login (domain.TokenCLI), never an API
// token. An unknown token is no error.
func Process(ctx context.Context, db bun.IDB, token string) *run {
	return &run{
		ctx:   ctx,
		db:    db,
		token: token,
	}
}

func (p *run) Run() {
	hash := password.TokenHash(p.token)
	_, err := p.db.NewDelete().Model((*domain.Session)(nil)).Where("token_hash = ?", hash).Exec(p.ctx)
	if err == nil {
		_, err = p.db.NewDelete().Model((*domain.APIToken)(nil)).Where("token_hash = ? AND kind = ?", hash, domain.TokenCLI).Exec(p.ctx)
	}
	p.SetErr(err)
}
