package listsessions

import (
	"context"
	"slices"
	"time"

	plumprimitive "github.com/cyril-fl/plum/primitive"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/secret"
	"github.com/uptrace/bun"
)

// The kinds of a Row.
const (
	KindSession = "session"
	KindToken   = "token"
)

// WebClient is the client of a session: only the web app logs in with a password.
const WebClient = "web"

// Row is a session or a token still valid. It carries neither the hash nor the token, which the base never holds.
type Row struct {
	ID         string    `json:"id"`
	Kind       string    `json:"kind"`
	Client     string    `json:"client"` // WebClient, or the name of the token (the CLI's, the OAuth client's)
	CreatedAt  time.Time `json:"created_at"`
	LastUsedAt time.Time `json:"last_used_at,omitzero"` // never used when absent
	ExpiresAt  time.Time `json:"expires_at,omitzero"`   // no limit when absent
}

type run struct {
	plumprimitive.Process
	cache

	ctx context.Context
	db  bun.IDB // *bun.DB or bun.Tx: tests run inside a rolled-back transaction
}

type cache struct {
	sessions []domain.Session
	tokens   []domain.APIToken
	rows     []Row
}

// Process lists the sessions and the tokens (API, CLI and OAuth) of the account of ctx that did not expire, the
// newest first: what revokesessions deletes at once.
func Process(ctx context.Context, db bun.IDB) *run {
	return &run{
		ctx: ctx,
		db:  db,
	}
}

func (p *run) Run() {
	p.loadSessions()
	p.loadTokens()
	p.buildRows()
}

// Getters & Setters

func (p *run) GetResult() []Row {
	return p.cache.rows
}

// Methods

func (p *run) loadSessions() {
	if p.HasErr() {
		return
	}
	err := p.db.NewSelect().Model(&p.cache.sessions).Column("id", "created_at", "last_seen_at", "expires_at").
		Where("user_id = ? AND expires_at > current_timestamp", domain.UserID(p.ctx)).Scan(p.ctx)
	p.SetErr(err)
}

// loadTokens opens the names, sealed with the key of the account.
func (p *run) loadTokens() {
	if p.HasErr() {
		return
	}
	userID := domain.UserID(p.ctx)
	if err := secret.Load(p.ctx, p.db, userID); err != nil {
		p.SetErr(err)
		return
	}
	err := p.db.NewSelect().Model(&p.cache.tokens).Column("id", "name", "created_at", "last_used_at", "expires_at").
		Where("user_id = ? AND (expires_at IS NULL OR expires_at > current_timestamp)", userID).Scan(p.ctx)
	p.SetErr(err)
}

func (p *run) buildRows() {
	if p.HasErr() {
		return
	}
	p.cache.rows = []Row{}
	for _, s := range p.cache.sessions {
		p.cache.rows = append(p.cache.rows, Row{ID: s.ID, Kind: KindSession, Client: WebClient, CreatedAt: s.CreatedAt, LastUsedAt: s.LastSeenAt, ExpiresAt: s.ExpiresAt})
	}
	for _, t := range p.cache.tokens {
		p.cache.rows = append(p.cache.rows, Row{ID: t.ID, Kind: KindToken, Client: string(t.Name), CreatedAt: t.CreatedAt, LastUsedAt: t.LastUsedAt, ExpiresAt: t.ExpiresAt})
	}
	slices.SortStableFunc(p.cache.rows, func(a, b Row) int { return b.CreatedAt.Compare(a.CreatedAt) })
}
