package cmdserve

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/cyril-fl/tide/v2/config"
	"github.com/cyril-fl/tide/v2/core/api"
	"github.com/cyril-fl/tide/v2/core/api/services/guard"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/server/mcphttp"
	"github.com/cyril-fl/tide/v2/core/server/oauth"
	"github.com/cyril-fl/tide/v2/core/services/noteindex"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/adduser"
	"github.com/cyril-fl/tide/v2/core/services/process/purgefiles"
	"github.com/cyril-fl/tide/v2/core/services/process/purgeinactive"
	"github.com/cyril-fl/tide/v2/core/services/process/purgeinvites"
	"github.com/cyril-fl/tide/v2/core/services/process/purgeitems"
	"github.com/cyril-fl/tide/v2/core/services/process/purgesessions"
	"github.com/cyril-fl/tide/v2/core/services/process/readserversettings"
	"github.com/cyril-fl/tide/v2/core/services/silo"
	"github.com/spf13/cobra"
	"github.com/uptrace/bun"
)

const (
	purgeInterval   = time.Hour
	shutdownTimeout = 10 * time.Second
)

// slowRequest is the duration past which withLog logs a request; a var for the tests.
var slowRequest = time.Second

// options are the flags of serve, read and checked.
type options struct {
	addr, origin, web, published string
	mcpAddr, mcpPublished        string
	// initial are the flags' values for the settings: stored at the first start, the base wins after.
	initial domain.ServerSettings
}

// Serve runs the API until SIGINT or SIGTERM; requests in progress finish first.
func Serve(cobra *cobra.Command, args []string) error {
	opts, err := readOptions(cobra)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(cobra.Context(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db := postgrey.GetDb()
	store, err := silo.New(ctx)
	if err != nil {
		return err
	}
	if err := addHost(ctx, db); err != nil {
		return err
	}
	if err := readSettings(ctx, db, opts); err != nil {
		return err
	}
	failed := make(chan error, 2)
	c := &controls{hasWeb: opts.web != ""}
	c.mcp = &serverSwitch{name: "MCP", addr: opts.mcpAddr, published: opts.mcpPublished, failed: failed, build: func() *http.Server {
		return mcpServer(opts, db, store, cobra.Root().Version)
	}}
	c.api = &serverSwitch{name: "API", addr: opts.addr, published: opts.published, failed: failed, build: func() *http.Server {
		return apiServer(opts, db, store, &c.web)
	}}
	status, err := startStatus(ctx, db, c, opts, cobra.Root().Version)
	if err != nil {
		return err
	}
	defer status.stop()
	// At startup, then every hour: a server runs for weeks.
	go func() {
		task := func() {
			if err := Cleanup(ctx, db, store); err != nil && ctx.Err() == nil {
				report("cleanup: %v", err)
			}
		}
		task()
		every(ctx, purgeInterval, task)
	}()

	c.api.set(true)
	watched := make(chan struct{})
	go func() {
		watchSettings(ctx, db, c)
		close(watched)
	}()

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	// The watcher first: it must not start a server once they are stopped.
	<-watched
	c.mcp.set(false)
	c.api.set(false)
	log.Print("stopped")
	return nil
}

// readSettings stores the flags' values as the settings of a server that has none yet, so a server that already ran
// keeps its behavior; the base wins from then on.
func readSettings(ctx context.Context, db bun.IDB, opts options) error {
	settings := readserversettings.Process(ctx, db, &opts.initial)
	settings.Run()
	return settings.GetErr()
}

// readOptions reads the flags of serve and checks their values.
func readOptions(cobra *cobra.Command) (options, error) {
	var opts options
	var err error
	flags := cobra.Flags()
	if opts.addr, err = flags.GetString("addr"); err != nil {
		return opts, err
	}
	if opts.origin, err = flags.GetString("origin"); err != nil {
		return opts, err
	}
	if err := guard.CheckOrigin(opts.origin); err != nil {
		return opts, err
	}
	if opts.web, err = flags.GetString("web"); err != nil {
		return opts, err
	}
	if opts.published, err = flags.GetString("published"); err != nil {
		return opts, err
	}
	if opts.published == "" {
		opts.published = opts.addr
	}
	if opts.mcpAddr, err = flags.GetString("mcp-addr"); err != nil {
		return opts, err
	}
	if opts.mcpPublished, err = flags.GetString("mcp-published"); err != nil {
		return opts, err
	}
	if opts.mcpPublished == "" {
		opts.mcpPublished = opts.mcpAddr
	}
	if opts.initial.AddUserMode, err = flags.GetString("add-user-mode"); err != nil {
		return opts, err
	}
	if opts.initial.CLITokenLifetime, err = flags.GetString("cli-token-lifetime"); err != nil {
		return opts, err
	}
	opts.initial.McpEnabled = opts.mcpAddr != ""
	opts.initial.WebEnabled = true
	opts.initial.InactiveAccounts = domain.InactiveAccounts[0] // no flag: the admin turns it on
	if err := readserversettings.Check(opts.initial); err != nil {
		return opts, fmt.Errorf("--add-user-mode or --cli-token-lifetime: %w", err)
	}
	return opts, nil
}

// Cleanup indexes the notes left unindexed and purges what expired, each step even when one fails: serve's hourly
// round, and the admin's "clean now". The files after the items: a note purged now frees its images in the same round.
// It returns the failures, joined, and notes when it ended in the server status, for the admin.
func Cleanup(ctx context.Context, db *bun.DB, store silo.Store) error {
	errs := []error{}
	if err := noteindex.FillAll(ctx, db); err != nil {
		errs = append(errs, fmt.Errorf("index notes: %w", err))
	}
	for _, step := range []struct {
		name    string
		process interface {
			Run()
			HasErr() bool
			GetErr() error
		}
	}{
		{"purge", purgeitems.Process(ctx, db)},
		{"purge files", purgefiles.Process(ctx, db, store)},
		// Before the sessions go: an expired one still tells when its account was last seen.
		{"purge inactive accounts", purgeinactive.Process(ctx, db, store)},
		{"purge sessions and API tokens", purgesessions.Process(ctx, db)},
		{"purge invites", purgeinvites.Process(ctx, db)},
	} {
		step.process.Run()
		if step.process.HasErr() {
			errs = append(errs, fmt.Errorf("%s: %w", step.name, step.process.GetErr()))
		}
	}
	// No row before the first serve: nothing to note then.
	if _, err := db.NewUpdate().Model((*domain.ServerStatus)(nil)).Set("cleaned_at = current_timestamp").Where("id").Exec(ctx); err != nil {
		errs = append(errs, fmt.Errorf("note the cleanup: %w", err))
	}
	return errors.Join(errs...)
}

// apiServer serves the API on opts.addr, with the web app of opts.web if any, while web is on.
func apiServer(opts options, db *bun.DB, store silo.Store, web *atomic.Bool) *http.Server {
	handler := api.New(db, store, opts.origin)
	if opts.web != "" {
		handler = withWeb(opts.web, handler, web)
	}
	if onLoopback(opts.published) {
		handler = withProxy(handler)
	}
	return &http.Server{
		Addr:              opts.addr,
		Handler:           withLog(handler),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       time.Minute,
	}
}

// mcpServer serves the MCP on opts.mcpAddr: the API's handler, without the web app nor the proxy, the tools call it
// in process. Beside /mcp, the OAuth endpoints, whose consent page counts the wrong passwords by address: behind the
// tunnel, its X-Forwarded-For.
func mcpServer(opts options, db *bun.DB, store silo.Store, version string) *http.Server {
	mux := http.NewServeMux()
	mux.Handle("/mcp", mcphttp.Handler(api.New(db, store, opts.origin), version))
	oauth.Routes(mux, db)
	var handler http.Handler = mux
	if onLoopback(opts.mcpPublished) {
		handler = withProxy(handler)
	}
	return &http.Server{
		Addr:              opts.mcpAddr,
		Handler:           withLog(handler),
		ReadHeaderTimeout: 5 * time.Second,
		// A tool can make several calls to the API, an export or an attached file move big bodies.
		ReadTimeout:  time.Minute,
		WriteTimeout: 5 * time.Minute,
		IdleTimeout:  time.Minute,
	}
}

// addHost creates the account of TIDE_HOST_NAME and TIDE_HOST_PASSWORD on a base with no account yet: a server
// put up from a compose file is reachable at once, without a shell on it. It does nothing once an account exists.
func addHost(ctx context.Context, db bun.IDB) error {
	name, pass := os.Getenv(config.Env("HOST_NAME")), os.Getenv(config.Env("HOST_PASSWORD"))
	if name == "" || pass == "" {
		return nil
	}
	taken, err := db.NewSelect().Model((*domain.User)(nil)).Exists(ctx)
	if err != nil || taken {
		return err
	}

	process := adduser.Process(ctx, db, adduser.Input{Name: name, Password: pass})
	process.Run()
	if process.HasErr() {
		return process.GetErr()
	}
	log.Printf("created the first account, %s: it manages the others", process.GetResult().Name)
	return nil
}

// every runs task at each interval until ctx ends.
func every(ctx context.Context, interval time.Duration, task func()) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			task()
		}
	}
}

// onLoopback tells if only this machine reaches addr: then the X-Forwarded-For of a request can only come from a proxy
// running here (tailscale serve), never from a client.
func onLoopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// withProxy gives the requests the client's address: behind a proxy, RemoteAddr is the proxy's for every device, and
// the login delay would block them all. The last X-Forwarded-For entry is the one the proxy wrote, the client cannot
// forge it.
func withProxy(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forwarded := r.Header.Values("X-Forwarded-For")
		if len(forwarded) > 0 {
			entries := strings.Split(forwarded[len(forwarded)-1], ",")
			if address := strings.TrimSpace(entries[len(entries)-1]); address != "" {
				r.RemoteAddr = net.JoinHostPort(address, "0")
			}
		}
		next.ServeHTTP(w, r)
	})
}

// withLog logs the method, path, status and duration of the requests that fail (>= 500) or take slowRequest or more:
// one line per request would drown the logs, the app makes many. The failures are also kept for the status row.
func withLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)
		took := time.Since(start)
		switch {
		case recorder.status >= 500:
			report("%s %s %d %s", r.Method, r.URL.Path, recorder.status, took.Round(time.Millisecond))
		case took >= slowRequest:
			log.Printf("%s %s %d %s", r.Method, r.URL.Path, recorder.status, took.Round(time.Millisecond))
		}
	})
}

// statusWriter keeps the status written through it.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

// Unwrap lets http.ResponseController reach the real writer: the import and the export lift their deadlines with it.
func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// withWeb serves the web app of dir next to the API, so both share one origin. A path that is no file is a page of
// the app: 200.html, the fallback `nuxt generate` writes, lets its router show it. A directory is never listed: only
// its index.html counts as a file, so /_nuxt/ gets the app, not the build's file list. While on is off (web_enabled),
// the pages answer 404 (not a failure for the logs) and the API still works.
func withWeb(dir string, api http.Handler, on *atomic.Bool) http.Handler {
	files := http.FileServer(http.Dir(dir))
	mux := http.NewServeMux()
	mux.Handle("/api/", api)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if !on.Load() {
			http.Error(w, "the web app is off: web_enabled is false", http.StatusNotFound)
			return
		}
		name := r.URL.Path
		if strings.HasSuffix(name, "/") {
			name += "index.html"
		}
		if f, err := http.Dir(dir).Open(name); err == nil {
			info, err := f.Stat()
			f.Close()
			if err == nil && !info.IsDir() {
				files.ServeHTTP(w, r)
				return
			}
		}
		http.ServeFile(w, r, filepath.Join(dir, "200.html"))
	})
	return mux
}
