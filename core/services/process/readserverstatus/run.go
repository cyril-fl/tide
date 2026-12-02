package readserverstatus

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"

	plumprimitive "github.com/cyril-fl/plum/primitive"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/silo"
	"github.com/uptrace/bun"
)

// SiloTimeout is how long the Silo check waits: an unreachable Silo is reported, it must not stall the command.
const SiloTimeout = 3 * time.Second

// ProbeTimeout is how long a request to serve's API, MCP or web app waits.
const ProbeTimeout = 2 * time.Second

// OnlineWindow and ActiveWindow are how recent the use of a session or an API token is for an account to count as
// online now and as active.
const (
	OnlineWindow = 5 * time.Minute
	ActiveWindow = 7 * 24 * time.Hour
)

// Status is what the admin sees of the server: the row serve publishes, the third parties it relies on and the usage
// of the base, made at the reading.
type Status struct {
	Server  *domain.ServerStatus `json:"server"`  // nil when no serve ever ran on this base
	Running bool                 `json:"running"` // its heartbeat is younger than domain.ServerStaleAfter
	// API, MCP and Web are requests made to the running serve, on the address it listens on, else the published one.
	API      Probe    `json:"api"`
	MCP      Probe    `json:"mcp"`
	Web      Probe    `json:"web"`
	Postgres Postgres `json:"postgres"`
	Silo     Silo     `json:"silo"`
	Usage    Usage    `json:"usage"`
}

// Probe is one request to serve: whether it answered as it should, and in how long. Not tried (serve stopped, the part
// off), it is zero.
type Probe struct {
	Tried   bool          `json:"tried"`
	OK      bool          `json:"ok"`
	Latency time.Duration `json:"latency_ns"`
	Error   string        `json:"error,omitempty"`
}

// Postgres is the base as the connection sees it.
type Postgres struct {
	Latency     time.Duration `json:"latency_ns"` // one query, in nanoseconds in JSON
	Version     string        `json:"version"`
	Size        int64         `json:"size"`        // bytes, the whole database
	Connections int64         `json:"connections"` // open ones on this database, this one included
}

// Silo is the storage of the files: whether it answers, and the bucket it should hold.
type Silo struct {
	OK      bool          `json:"ok"`
	Latency time.Duration `json:"latency_ns"` // one Ping, zero when Silo does not answer
	Error   string        `json:"error,omitempty"`
	Bucket  string        `json:"bucket"`
	// Endpoint is S3_ENDPOINT, where serve and this process reach Silo.
	Endpoint string `json:"endpoint"`
}

// Usage is what the accounts hold, across all of them.
type Usage struct {
	Accounts int64 `json:"accounts"`
	Disabled int64 `json:"disabled"`
	// Online and Active7d count the accounts with a session or an API token used within OnlineWindow and ActiveWindow.
	Online    int64 `json:"online"`
	Active7d  int64 `json:"active_7d" bun:"active_7d"`
	Files     int64 `json:"files"`
	FilesSize int64 `json:"files_size"` // bytes
	Orphans   int64 `json:"orphans"`    // files no note cites since the last cleanup: purgefiles deletes them in time
	Trash     int64 `json:"trash"`      // items in the trash, notes and folders
	// TrashSize is the stored text of the trashed notes, sealed: the files they cite are not counted, only the notes
	// themselves say which they are, and they are sealed.
	TrashSize int64 `json:"trash_size"`
	// TrashRetentionDays is the retention most accounts have (it is a setting of each account), 0 when they keep it forever.
	TrashRetentionDays int `json:"trash_retention_days"`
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
	p.readPostgres()
	p.readUsage()
	p.pingSilo()
	p.probeServe()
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
	p.cache.result.Postgres.Latency = time.Since(start)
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

func (p *run) readPostgres() {
	if p.HasErr() {
		return
	}
	p.SetErr(p.db.NewRaw(`SELECT current_setting('server_version') AS version, pg_database_size(current_database()) AS size,
		(SELECT count(*) FROM pg_stat_activity WHERE datname = current_database()) AS connections`).
		Scan(p.ctx, &p.cache.result.Postgres.Version, &p.cache.result.Postgres.Size, &p.cache.result.Postgres.Connections))
}

// readUsage counts in one query: the figures cross the accounts, which no API route does.
func (p *run) readUsage() {
	if p.HasErr() {
		return
	}
	p.SetErr(p.db.NewRaw(`
		SELECT
			(SELECT count(*) FROM users) AS accounts,
			(SELECT count(*) FROM users WHERE disabled) AS disabled,
			(SELECT count(DISTINCT user_id) FROM (
				SELECT user_id FROM sessions WHERE last_seen_at > current_timestamp - make_interval(secs => ?)
				UNION ALL SELECT user_id FROM api_tokens WHERE last_used_at > current_timestamp - make_interval(secs => ?)) AS seen) AS online,
			(SELECT count(DISTINCT user_id) FROM (
				SELECT user_id FROM sessions WHERE last_seen_at > current_timestamp - make_interval(secs => ?)
				UNION ALL SELECT user_id FROM api_tokens WHERE last_used_at > current_timestamp - make_interval(secs => ?)) AS seen) AS active_7d,
			(SELECT count(*) FROM files) AS files,
			(SELECT coalesce(sum(size), 0) FROM files) AS files_size,
			(SELECT count(*) FROM files WHERE orphaned_at IS NOT NULL) AS orphans,
			(SELECT count(*) FROM items WHERE deleted_at IS NOT NULL) AS trash,
			(SELECT coalesce(sum(octet_length(mn.content)), 0) FROM metadata_notes AS mn JOIN items AS i ON i.id = mn.item_id
				WHERE i.deleted_at IS NOT NULL) AS trash_size,
			coalesce((SELECT mode() WITHIN GROUP (ORDER BY trash_retention_days) FROM users), 0) AS trash_retention_days`,
		OnlineWindow.Seconds(), OnlineWindow.Seconds(), ActiveWindow.Seconds(), ActiveWindow.Seconds()).
		Scan(p.ctx, &p.cache.result.Usage))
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
	result := &p.cache.result.Silo
	result.Bucket = strings.TrimSpace(os.Getenv("S3_BUCKET"))
	result.Endpoint = strings.TrimSpace(os.Getenv("S3_ENDPOINT"))
	result.OK = err == nil
	if err != nil {
		result.Error = err.Error()
		return
	}
	result.Latency = time.Since(start)
}

// probeServe asks the running serve: the API answers anything on /api/, the web app a page (200) while it is on, the
// MCP anything on /mcp while it runs.
func (p *run) probeServe() {
	server := p.cache.result.Server
	if !p.cache.result.Running {
		return
	}
	result := &p.cache.result
	result.API = probe(p.ctx, "/api/", false, server.APIListen, server.APIAddr)
	if server.WebOn {
		result.Web = probe(p.ctx, "/", true, server.APIListen, server.APIAddr)
	}
	if server.MCPListen != "" {
		result.MCP = probe(p.ctx, "/mcp", false, server.MCPListen, server.MCPAddr)
	}
}

// probe GETs path on the first address that answers: the one serve listens on (this process may run in its
// container), then the published one (it may run on the host). Any answer will do unless want200.
func probe(ctx context.Context, path string, want200 bool, addrs ...string) Probe {
	result := Probe{Tried: true}
	for _, addr := range addrs {
		if addr == "" {
			continue
		}
		start := time.Now()
		status, err := get(ctx, "http://"+dialable(addr)+path)
		if err != nil {
			result.Error = err.Error()
			continue
		}
		result.Latency = time.Since(start)
		result.OK = !want200 || status == http.StatusOK
		result.Error = ""
		if !result.OK {
			result.Error = http.StatusText(status)
		}
		return result
	}
	return result
}

func get(ctx context.Context, url string) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, ProbeTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return 0, err
	}
	response.Body.Close()
	return response.StatusCode, nil
}

// dialable makes ":8080" (every interface) a host to dial.
func dialable(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return "127.0.0.1" + addr
	}
	return addr
}
