package listactivity

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	plumprimitive "github.com/cyril-fl/plum/primitive"
	"github.com/cyril-fl/tide/v2/core/services/secret"
	"github.com/uptrace/bun"
)

var (
	ErrUnknownPeriod = errors.New("the period must be 1d, 7d, 30d, 90d, 180d or all")
	ErrNotFound      = errors.New("account not found")
)

// Periods are the spans the admin reads the journal over, the shortest first: a day, a week, a month, 3 and 6 months,
// or everything kept.
var Periods = []string{"1d", "7d", "30d", "90d", "180d", "all"}

var spans = map[string]time.Duration{"1d": 24 * time.Hour, "7d": 7 * 24 * time.Hour, "30d": 30 * 24 * time.Hour,
	"90d": 90 * 24 * time.Hour, "180d": 180 * 24 * time.Hour, "all": 0}

// Input narrows the journal: one account by name, one kind, the period (7d when empty), the newest Limit entries (all
// when 0).
type Input struct {
	Name   string
	Kind   string
	Period string
	Limit  int
}

// Row is an entry as the server's admin sees it, its title opened.
type Row struct {
	At      time.Time `json:"at"`
	Account string    `json:"account"`
	Kind    string    `json:"kind"`
	Title   string    `json:"title,omitempty"`
	Count   int       `json:"count,omitempty"`
	ItemID  string    `json:"item_id,omitempty"`
	Source  string    `json:"source"`
}

type run struct {
	plumprimitive.Process
	cache

	ctx   context.Context
	db    bun.IDB // *bun.DB or bun.Tx: tests run inside a rolled-back transaction
	input Input
}

type cache struct {
	rows []Row
}

// Process lists the journal of every account, or of one, the newest first: for the server's admin, not for an
// account of ctx. It opens the titles with the key of each account.
func Process(ctx context.Context, db bun.IDB, input Input) *run {
	return &run{
		ctx:   ctx,
		db:    db,
		input: input,
	}
}

func (p *run) Run() {
	p.ensureInput()
	p.loadRows()
}

// Getters & Setters

func (p *run) GetResult() []Row {
	return p.cache.rows
}

// Methods

func (p *run) ensureInput() {
	p.input.Name, p.input.Kind = strings.TrimSpace(p.input.Name), strings.TrimSpace(p.input.Kind)
	if p.input.Period == "" {
		p.input.Period = "7d"
	}
	if !slices.Contains(Periods, p.input.Period) {
		p.SetErr(ErrUnknownPeriod)
		return
	}
	if p.input.Name == "" {
		return
	}
	exists, err := p.db.NewSelect().Table("users").Where("lower(name) = lower(?)", p.input.Name).Exists(p.ctx)
	if err == nil && !exists {
		err = ErrNotFound
	}
	p.SetErr(err)
}

// loadRows reads the titles sealed, then opens them once the key of each account they belong to is loaded.
func (p *run) loadRows() {
	if p.HasErr() {
		return
	}

	var rows []struct {
		Row
		UserID string
		Sealed string
	}
	query := p.db.NewSelect().Table("activities").TableExpr("users AS u").
		ColumnExpr("activities.at, u.name AS account, activities.kind, coalesce(activities.title, '') AS sealed").
		ColumnExpr("coalesce(activities.count, 0) AS count, coalesce(activities.item_id::text, '') AS item_id, activities.source, activities.user_id").
		Where("u.id = activities.user_id").
		OrderExpr("activities.at DESC, activities.id")
	if span := spans[p.input.Period]; span > 0 {
		query = query.Where("activities.at > ?", time.Now().Add(-span))
	}
	if p.input.Name != "" {
		query = query.Where("lower(u.name) = lower(?)", p.input.Name)
	}
	if p.input.Kind != "" {
		query = query.Where("activities.kind = ?", p.input.Kind)
	}
	if p.input.Limit > 0 {
		query = query.Limit(int64(p.input.Limit))
	}
	if err := query.Scan(p.ctx, &rows); err != nil {
		p.SetErr(err)
		return
	}

	p.cache.rows = make([]Row, len(rows))
	for i, row := range rows {
		if row.Sealed != "" {
			if err := secret.Load(p.ctx, p.db, row.UserID); err != nil {
				p.SetErr(err)
				return
			}
			title, err := secret.Open(row.Sealed)
			if err != nil {
				p.SetErr(err)
				return
			}
			row.Title = title
		}
		p.cache.rows[i] = row.Row
	}
}
