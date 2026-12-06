package exportaccount

import (
	"context"
	"time"

	plumprimitive "github.com/cyril-fl/plum/primitive"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/process/listapitokens"
	"github.com/cyril-fl/tide/v2/core/services/secret"
	"github.com/uptrace/bun"
)

// Account is account.json: what the base keeps of an account besides its notes and images, which the notes' export
// gives. No secret: the hashes and the key are json:"-" or left out.
type Account struct {
	ExportedAt time.Time         `json:"exported_at"`
	User       domain.User       `json:"user"` // profile, settings, snippets, skills, saved searches
	Versions   []Version         `json:"versions"`
	Activity   []domain.Activity `json:"activity"`
	Tokens     []domain.APIToken `json:"tokens"`
	Sessions   []Session         `json:"sessions"`
}

// Version is a past text of a note, trashed notes included, with the note it belongs to.
type Version struct {
	NoteID    string      `bun:"note_id" json:"note_id"`
	Title     secret.Text `bun:"title" json:"title,omitempty" swaggertype:"string"`
	Content   secret.Text `bun:"content" json:"content" swaggertype:"string"`
	Conflict  bool        `bun:"conflict" json:"conflict"`
	CreatedAt time.Time   `bun:"created_at" json:"created_at"`
}

// Session is a device logged in, without its token's hash.
type Session struct {
	CreatedAt  time.Time `bun:"created_at" json:"created_at"`
	ExpiresAt  time.Time `bun:"expires_at" json:"expires_at"`
	LastSeenAt time.Time `bun:"last_seen_at" json:"last_seen_at"`
}

type run struct {
	plumprimitive.Process
	cache

	ctx context.Context
	db  bun.IDB // *bun.DB or bun.Tx: tests run inside a rolled-back transaction
}

type cache struct {
	account Account
}

// Process gathers the data of the account of ctx for GET /api/me/export (GDPR access and portability, #308).
// TODO: the whole file is built in memory, versions included; stream it if an account's history grows too big for it.
func Process(ctx context.Context, db bun.IDB) *run {
	return &run{
		ctx: ctx,
		db:  db,
	}
}

func (p *run) Run() {
	p.cache.account.ExportedAt = time.Now()
	p.loadUser()
	p.loadVersions()
	p.loadActivity()
	p.loadTokens()
	p.loadSessions()
}

// Getters & Setters

func (p *run) GetResult() Account {
	return p.cache.account
}

// Methods

func (p *run) loadUser() {
	p.SetErr(p.db.NewSelect().Model(&p.cache.account.User).Where("id = ?", domain.UserID(p.ctx)).Scan(p.ctx))
}

func (p *run) loadVersions() {
	if p.HasErr() {
		return
	}
	p.cache.account.Versions = []Version{}
	p.SetErr(p.db.NewSelect().TableExpr("note_versions AS nv").Join("JOIN items AS i ON i.id = nv.item_id").
		ColumnExpr("nv.item_id AS note_id, i.title, nv.content, nv.conflict, nv.created_at").
		Where("i.user_id = ?", domain.UserID(p.ctx)).
		OrderExpr("nv.item_id, nv.created_at DESC").
		Scan(p.ctx, &p.cache.account.Versions))
}

func (p *run) loadActivity() {
	if p.HasErr() {
		return
	}
	p.cache.account.Activity = []domain.Activity{}
	p.SetErr(p.db.NewSelect().Model(&p.cache.account.Activity).Where("user_id = ?", domain.UserID(p.ctx)).OrderExpr("at DESC, id").Scan(p.ctx))
}

func (p *run) loadTokens() {
	if p.HasErr() {
		return
	}
	process := listapitokens.Process(p.ctx, p.db)
	process.Run()
	p.cache.account.Tokens = append([]domain.APIToken{}, process.GetResult()...)
	p.SetErr(process.GetErr())
}

func (p *run) loadSessions() {
	if p.HasErr() {
		return
	}
	p.cache.account.Sessions = []Session{}
	p.SetErr(p.db.NewSelect().Table("sessions").Column("created_at", "expires_at", "last_seen_at").
		Where("user_id = ?", domain.UserID(p.ctx)).OrderExpr("created_at DESC").
		Scan(p.ctx, &p.cache.account.Sessions))
}
