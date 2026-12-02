package createapitoken

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	plumprimitive "github.com/cyril-fl/plum/primitive"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/activity"
	"github.com/cyril-fl/tide/v2/core/services/password"
	"github.com/cyril-fl/tide/v2/core/services/secret"
	"github.com/uptrace/bun"
)

// Prefix starts every API token: auth tells it from a session token by it, and a leaked one is recognizable.
const Prefix = "notes_"

// CLIPrefix starts the tokens of the CLI's login (domain.TokenCLI).
const CLIPrefix = "tide_cli_"

// Lifetimes are the durations a token can be given; 0 is no limit.
var Lifetimes = map[string]time.Duration{
	"7d":    7 * 24 * time.Hour,
	"30d":   30 * 24 * time.Hour,
	"90d":   90 * 24 * time.Hour,
	"1y":    365 * 24 * time.Hour,
	"never": 0,
}

// DefaultLifetime is the duration of a token when none is asked.
const DefaultLifetime = "90d"

// MaxName is the most runes the name of a token has.
const MaxName = 100

var (
	ErrNoName          = errors.New("the token needs a name")
	ErrLongName        = errors.New("the name of the token has at most 100 characters")
	ErrInvalidLifetime = errors.New("expires_in must be one of 7d, 30d, 90d, 1y, never")
)

type Input struct {
	Name string `json:"name"`
	// ExpiresIn is how long the token works, 90d when left out.
	ExpiresIn string `json:"expires_in" binding:"optional" enums:"7d,30d,90d,1y,never"`
	// ReadOnly makes a token that reads the notes and changes nothing.
	ReadOnly bool `json:"read_only" binding:"optional"`
	// Kind is domain.TokenAPI when empty; only the CLI's login (polldevicecode) makes a domain.TokenCLI.
	Kind string `json:"-"`
}

// Result is the new token: Token is shown once, the base keeps only its hash.
type Result struct {
	Token    string          `json:"token"`
	APIToken domain.APIToken `json:"api_token"`
}

type run struct {
	plumprimitive.Process
	cache

	ctx   context.Context
	db    bun.IDB // *bun.DB or bun.Tx: tests run inside a rolled-back transaction
	input Input
}

type cache struct {
	lifetime time.Duration
	result   Result
}

// Process gives the account of ctx a new API token.
func Process(ctx context.Context, db bun.IDB, input Input) *run {
	return &run{
		ctx:   ctx,
		db:    db,
		input: input,
	}
}

func (p *run) Run() {
	p.ensureInput()
	p.saveToken()
}

// Getters & Setters

func (p *run) GetResult() Result {
	return p.cache.result
}

// Methods

func (p *run) ensureInput() {
	p.input.Name = strings.TrimSpace(p.input.Name)
	if p.input.Name == "" {
		p.SetErr(ErrNoName)
		return
	}
	if utf8.RuneCountInString(p.input.Name) > MaxName {
		p.SetErr(ErrLongName)
		return
	}
	if p.input.Kind == "" {
		p.input.Kind = domain.TokenAPI
	}
	if p.input.ExpiresIn == "" {
		p.input.ExpiresIn = DefaultLifetime
	}
	lifetime, ok := Lifetimes[p.input.ExpiresIn]
	if !ok {
		p.SetErr(ErrInvalidLifetime)
		return
	}
	p.cache.lifetime = lifetime
}

func (p *run) saveToken() {
	if p.HasErr() {
		return
	}

	prefix := Prefix
	if p.input.Kind == domain.TokenCLI {
		prefix = CLIPrefix
	}
	p.cache.result.Token = prefix + password.Token()
	token := &p.cache.result.APIToken
	token.Kind = p.input.Kind
	token.UserID = domain.UserID(p.ctx)
	token.TokenHash = password.TokenHash(p.cache.result.Token)
	token.ReadOnly = p.input.ReadOnly
	if p.cache.lifetime > 0 {
		token.ExpiresAt = time.Now().Add(p.cache.lifetime)
	}
	sealed, err := secret.Seal(token.UserID, p.input.Name)
	if err != nil {
		p.SetErr(err)
		return
	}
	token.Name = sealed
	// The CLI's token is its login; an API token, one given to a script or an agent.
	entry := activity.Entry{Kind: activity.TokenCreated, Title: p.input.Name}
	if p.input.Kind == domain.TokenCLI {
		entry.Kind = activity.Login
	}
	err = p.db.RunInTx(p.ctx, nil, func(_ context.Context, tx bun.Tx) error {
		if err := tx.NewInsert().Model(token).Returning("id, created_at").Scan(p.ctx); err != nil {
			return err
		}
		return activity.Write(p.ctx, tx, entry)
	})
	token.Name = secret.Text(p.input.Name) // shown in clear to who created it
	p.SetErr(err)
}
