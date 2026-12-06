package listusers

import (
	"context"
	"time"

	plumprimitive "github.com/cyril-fl/plum/primitive"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/uptrace/bun"
)

// Row is an account as the server's admin sees it.
type Row struct {
	Name      string    `json:"name"`
	Admin     bool      `json:"admin"`
	Plan      string    `json:"plan"`
	Disabled  bool      `json:"disabled"`
	CreatedAt time.Time `json:"created_at"`
	// LastActive is the latest use of a session or an API token the base still holds, zero when it holds none: an
	// expired session is purged, so a long-gone account has none. Exact to the minute (domain.SeenEvery).
	LastActive time.Time `json:"last_active,omitzero"`
	Notes      int       `json:"notes"`    // live notes, the trash left out
	Sessions   int       `json:"sessions"` // sessions not expired
	Tokens     int       `json:"tokens"`   // API, CLI and OAuth tokens not expired
	// The storage of the account, in bytes. Texts are the stored (sealed) ones; the files they cite are in FilesSize.
	NotesSize int64 `json:"notes_size"`
	Files     int   `json:"files"`
	FilesSize int64 `json:"files_size"`
	Trash     int   `json:"trash"` // trashed notes and folders
	TrashSize int64 `json:"trash_size"`
}

// Storage is what the account holds in all, in bytes: its notes, its files and its trash.
func (r Row) Storage() int64 { return r.NotesSize + r.FilesSize + r.TrashSize }

type run struct {
	plumprimitive.Process
	cache

	ctx context.Context
	db  bun.IDB // *bun.DB or bun.Tx: tests run inside a rolled-back transaction
}

type cache struct {
	rows []Row
}

// Process lists every account of the base, the oldest first: for the server's admin, not for an account of ctx.
func Process(ctx context.Context, db bun.IDB) *run {
	return &run{
		ctx: ctx,
		db:  db,
	}
}

func (p *run) Run() {
	p.loadRows()
}

// Getters & Setters

func (p *run) GetResult() []Row {
	return p.cache.rows
}

// Methods

// loadRows counts in subqueries, so no join multiplies another's rows.
func (p *run) loadRows() {
	var rows []Row
	err := p.db.NewRaw(`
		SELECT u.name, u.admin, u.plan, u.disabled, u.created_at,
			(SELECT count(*) FROM items AS i WHERE i.user_id = u.id AND i.kind = ? AND i.deleted_at IS NULL) AS notes,
			(SELECT count(*) FROM sessions AS s WHERE s.user_id = u.id AND s.expires_at > current_timestamp) AS sessions,
			(SELECT count(*) FROM api_tokens AS t WHERE t.user_id = u.id AND (t.expires_at IS NULL OR t.expires_at > current_timestamp)) AS tokens,
			(SELECT coalesce(sum(octet_length(mn.content)), 0) FROM metadata_notes AS mn JOIN items AS i ON i.id = mn.item_id
				WHERE i.user_id = u.id AND i.deleted_at IS NULL) AS notes_size,
			(SELECT count(*) FROM files AS f WHERE f.user_id = u.id) AS files,
			(SELECT coalesce(sum(f.size), 0) FROM files AS f WHERE f.user_id = u.id) AS files_size,
			(SELECT count(*) FROM items AS i WHERE i.user_id = u.id AND i.deleted_at IS NOT NULL) AS trash,
			(SELECT coalesce(sum(octet_length(mn.content)), 0) FROM metadata_notes AS mn JOIN items AS i ON i.id = mn.item_id
				WHERE i.user_id = u.id AND i.deleted_at IS NOT NULL) AS trash_size,
			greatest(
				(SELECT max(s.last_seen_at) FROM sessions AS s WHERE s.user_id = u.id),
				(SELECT max(t.last_used_at) FROM api_tokens AS t WHERE t.user_id = u.id)
			) AS last_active
		FROM users AS u ORDER BY u.created_at, u.name`,
		domain.NOTE).
		Scan(p.ctx, &rows)
	p.cache.rows = append([]Row{}, rows...)
	p.SetErr(err)
}
