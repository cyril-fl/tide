package listtrash

import (
	"context"
	"time"

	"github.com/cyril-fl/tide/v2/core/services/secret"

	plumprimitive "github.com/cyril-fl/plum/primitive"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/uptrace/bun"
)

// Trashed is what was removed in one go: the item and how many items went with it.
type Trashed struct {
	ID        string      `json:"id"`
	Kind      domain.Kind `json:"kind"`
	Title     secret.Text `json:"title" swaggertype:"string"`
	DeletedAt time.Time   `json:"deleted_at"`
	Inside    int         `json:"inside"`
}

type run struct {
	plumprimitive.Process
	cache

	ctx    context.Context
	db     bun.IDB // *bun.DB or bun.Tx: tests run inside a rolled-back transaction
	limit  int     // 0: every removal
	offset int
}

type cache struct {
	result []Trashed
	total  int
}

func Process(ctx context.Context, db bun.IDB) *run {
	return &run{
		ctx: ctx,
		db:  db,
	}
}

// Page keeps limit removals (0: all) after offset, in the order of the list.
func (p *run) Page(limit, offset int) *run {
	p.limit, p.offset = limit, offset
	return p
}

func (p *run) Run() {
	p.loadTrash()
}

// Getters & Setters

// GetResult returns the page of the trash, last removed first.
func (p *run) GetResult() []Trashed {
	return p.cache.result
}

// GetTotal counts every removal, not only the page.
func (p *run) GetTotal() int {
	return p.cache.total
}

// Methods

// loadTrash lists the root of each removal: deleteitems gives a whole subtree the same deleted_at, so an item whose
// parent was removed at the same time is inside that removal, not one of its own. Raw SQL: bun's soft_delete would hide them.
func (p *run) loadTrash() {
	p.SetErr(p.db.NewRaw(`
		SELECT i.id, i.kind, i.title, i.deleted_at,
			(WITH RECURSIVE inside AS (
				SELECT child.id FROM items AS child WHERE child.parent_id = i.id AND child.deleted_at = i.deleted_at
				UNION SELECT child.id FROM items AS child JOIN inside ON child.parent_id = inside.id WHERE child.deleted_at = i.deleted_at
			) SELECT count(*) FROM inside) AS inside
		FROM items AS i
		LEFT JOIN items AS parent ON parent.id = i.parent_id
		WHERE i.user_id = ? AND i.deleted_at IS NOT NULL AND parent.deleted_at IS DISTINCT FROM i.deleted_at
		ORDER BY i.deleted_at DESC`, domain.UserID(p.ctx)).
		Scan(p.ctx, &p.cache.result))
	domain.SortFold(p.cache.result, func(t Trashed) string { return string(t.Title) }, func(a, b Trashed) int { return b.DeletedAt.Compare(a.DeletedAt) })
	// Paged here, not in SQL: the order is that of SortFold, on the opened titles.
	p.cache.total = len(p.cache.result)
	p.cache.result = p.cache.result[min(p.offset, p.cache.total):]
	if p.limit > 0 {
		p.cache.result = p.cache.result[:min(p.limit, len(p.cache.result))]
	}
}
