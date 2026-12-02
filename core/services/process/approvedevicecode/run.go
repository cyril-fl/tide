package approvedevicecode

import (
	"context"
	"errors"
	"strings"

	plumprimitive "github.com/cyril-fl/plum/primitive"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/uptrace/bun"
)

var ErrUnknownCode = errors.New("no login of the CLI waits for this code: it may have expired, run tide login again")

type Input struct {
	// UserCode is the code the CLI shows, in any case, with or without its dash.
	UserCode string `json:"user_code"`
	// Allow gives the CLI a token of the account; false refuses it.
	Allow bool `json:"allow"`
}

type run struct {
	plumprimitive.Process

	ctx   context.Context
	db    bun.IDB // *bun.DB or bun.Tx: tests run inside a rolled-back transaction
	input Input
}

// Process allows, or refuses, the login of the CLI that shows the user code, for the account of ctx. A code decided,
// expired or unknown is ErrUnknownCode: the route counts those, the code must not be guessed.
func Process(ctx context.Context, db bun.IDB, input Input) *run {
	return &run{
		ctx:   ctx,
		db:    db,
		input: input,
	}
}

func (p *run) Run() {
	p.ensureInput()
	p.saveDecision()
}

// Methods

func (p *run) ensureInput() {
	p.input.UserCode = Normalize(p.input.UserCode)
}

func (p *run) saveDecision() {
	if p.HasErr() {
		return
	}

	query := p.db.NewUpdate().Model((*domain.DeviceCode)(nil)).
		Where("user_code = ? AND expires_at > current_timestamp AND user_id IS NULL AND NOT denied", p.input.UserCode)
	if p.input.Allow {
		query.Set("user_id = ?", domain.UserID(p.ctx))
	} else {
		query.Set("denied = true")
	}
	result, err := query.Exec(p.ctx)
	if err == nil {
		var decided int64
		if decided, err = result.RowsAffected(); err == nil && decided == 0 {
			err = ErrUnknownCode
		}
	}
	p.SetErr(err)
}

// Helpers

// Normalize is a user code as the base keeps it: upper case, without its dash nor spaces.
func Normalize(code string) string {
	return strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(code))
}
