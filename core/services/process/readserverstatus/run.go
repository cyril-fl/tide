package readserverstatus

import (
	"context"
	"database/sql"
	"errors"
	"time"

	plumprimitive "github.com/cyril-fl/plum/primitive"
	"github.com/cyril-fl/tide/core/domain"
	"github.com/cyril-fl/tide/core/services/silo"
	"github.com/uptrace/bun"
)

// SiloTimeout is how long the Silo check waits: an unreachable Silo is reported, it must not stall the command.
const SiloTimeout = 3 * time.Second

// Status is what the admin sees of the server: the row serve publishes, and counts made at the reading.
type Status struct {
	Server  *domain.ServerStatus `json:"server"`  // nil when no serve ever ran on this base
	Running bool                 `json:"running"` // its heartbeat is younger than domain.ServerStaleAfter
	// DatabaseLatency and SiloLatency are the time one query and one Ping took, in nanoseconds in JSON.
	DatabaseLatency time.Duration `json:"database_latency_ns"`
	SiloOK          bool          `json:"silo_ok"`
	SiloLatency     time.Duration `json:"silo_latency_ns"` // zero when Silo does not answer
	SiloError       string        `json:"silo_error,omitempty"`

	Accounts  int64 `json:"accounts"`
	Notes     int64 `json:"notes"`
	Folders   int64 `json:"folders"`
	Files     int64 `json:"files"`
	FilesSize int64 `json:"files_size"` // bytes
	Trash     int64 `json:"trash"`      // items in the trash, notes and folders
	Sessions  int64 `json:"sessions"`
	APITokens int64 `json:"api_tokens"`
}

type run struct {
	plumprimitive.Process
	cache

	ctx     context.Context
	db      bun.IDB // *bun.DB or bun.Tx: tests run inside a rolled-back transaction
	connect func(context.Context) (silo.Store, error)
}

type cache struct {
	result Status
}

// Process assembles the status. A failing query is an error: the base is unreachable, and the result keeps what was read
// (Silo is checked anyway). Silo is not an error: connect (silo.New) and the Ping of its store, within SiloTimeout,
// only set SiloOK and SiloError.
//
// The counts cross the accounts: the admin's exception to "every query filters by account". No API route gives them.
func Process(ctx context.Context, db bun.IDB, connect func(context.Context) (silo.Store, error)) *run {
	return &run{
		ctx:     ctx,
		db:      db,
		connect: connect,
	}
}

func (p *run) Run() {
	p.pingDatabase()
	p.loadServer()
	p.countItems()
	p.countOthers()
	p.pingSilo()
}

// Getters & Setters

func (p *run) GetResult() Status {
	return p.cache.result
}

// Methods

func (p *run) pingDatabase() {
	start := time.Now()
	var one int
	p.SetErr(p.db.NewSelect().ColumnExpr("1").Scan(p.ctx, &one))
	p.cache.result.DatabaseLatency = time.Since(start)
}

func (p *run) loadServer() {
	if p.HasErr() {
		return
	}
	status := domain.ServerStatus{}
	err := p.db.NewSelect().Model(&status).Where("id").Scan(p.ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return
	}
	p.SetErr(err)
	if err == nil {
		p.cache.result.Server = &status
		p.cache.result.Running = status.StoppedAt.IsZero() && time.Since(status.HeartbeatAt) < domain.ServerStaleAfter
	}
}

func (p *run) countItems() {
	result := &p.cache.result
	result.Notes = p.count((*domain.Item)(nil), "kind = ?", domain.NOTE)
	result.Folders = p.count((*domain.Item)(nil), "kind = ?", domain.FOLDER)
	if p.HasErr() {
		return
	}
	trash, err := p.db.NewSelect().Model((*domain.Item)(nil)).WhereDeleted().Count(p.ctx)
	result.Trash = trash
	p.SetErr(err)
}

func (p *run) countOthers() {
	result := &p.cache.result
	result.Accounts = p.count((*domain.User)(nil), "TRUE")
	result.Files = p.count((*domain.File)(nil), "TRUE")
	result.Sessions = p.count((*domain.Session)(nil), "expires_at > current_timestamp")
	result.APITokens = p.count((*domain.APIToken)(nil), "expires_at IS NULL OR expires_at > current_timestamp")
	if p.HasErr() {
		return
	}
	p.SetErr(p.db.NewSelect().Model((*domain.File)(nil)).ColumnExpr("coalesce(sum(size), 0)").Scan(p.ctx, &result.FilesSize))
}

// pingSilo runs whatever the base says: the two are independent.
func (p *run) pingSilo() {
	ctx, cancel := context.WithTimeout(p.ctx, SiloTimeout)
	defer cancel()
	start := time.Now()
	store, err := p.connect(ctx)
	if err == nil {
		err = store.Ping(ctx)
	}
	p.cache.result.SiloOK = err == nil
	if err != nil {
		p.cache.result.SiloError = err.Error()
		return
	}
	p.cache.result.SiloLatency = time.Since(start)
}

// Helpers

// count is 0 once an error is recorded.
func (p *run) count(model any, where string, args ...any) int64 {
	if p.HasErr() {
		return 0
	}
	count, err := p.db.NewSelect().Model(model).Where(where, args...).Count(p.ctx)
	p.SetErr(err)
	return count
}
