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
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/cyril-fl/tide/config"
	"github.com/cyril-fl/tide/core/api"
	"github.com/cyril-fl/tide/core/api/services/guard"
	"github.com/cyril-fl/tide/core/domain"
	"github.com/cyril-fl/tide/core/server/mcphttp"
	"github.com/cyril-fl/tide/core/server/oauth"
	"github.com/cyril-fl/tide/core/services/noteindex"
	"github.com/cyril-fl/tide/core/services/postgrey"
	"github.com/cyril-fl/tide/core/services/process/adduser"
	"github.com/cyril-fl/tide/core/services/process/createapitoken"
	"github.com/cyril-fl/tide/core/services/process/polldevicecode"
	"github.com/cyril-fl/tide/core/services/process/purgefiles"
	"github.com/cyril-fl/tide/core/services/process/purgeinvites"
	"github.com/cyril-fl/tide/core/services/process/purgeitems"
	"github.com/cyril-fl/tide/core/services/process/purgesessions"
	"github.com/cyril-fl/tide/core/services/silo"
	"github.com/spf13/cobra"
	"github.com/uptrace/bun"
)

const (
	purgeInterval   = time.Hour
	shutdownTimeout = 10 * time.Second
)

// slowRequest is the duration past which withLog logs a request; a var for the tests.
var slowRequest = time.Second

// Serve runs the API until SIGINT or SIGTERM; requests in progress finish first.
func Serve(cobra *cobra.Command, args []string) error {
	addr, err := cobra.Flags().GetString("addr")
	if err != nil {
		return err
	}
	origin, err := cobra.Flags().GetString("origin")
	if err != nil {
		return err
	}
	if err := guard.CheckOrigin(origin); err != nil {
		return err
	}
	web, err := cobra.Flags().GetString("web")
	if err != nil {
		return err
	}
	published, err := cobra.Flags().GetString("published")
	if err != nil {
		return err
	}
	if published == "" {
		published = addr
	}
	mcpAddr, err := cobra.Flags().GetString("mcp-addr")
	if err != nil {
		return err
	}
	mcpPublished, err := cobra.Flags().GetString("mcp-published")
	if err != nil {
		return err
	}
	if mcpPublished == "" {
		mcpPublished = mcpAddr
	}
	addUserMode, err := cobra.Flags().GetString("add-user-mode")
	if err != nil {
		return err
	}
	if !slices.Contains(domain.AddUserModes, addUserMode) {
		return fmt.Errorf("--add-user-mode must be one of %v", domain.AddUserModes)
	}
	if polldevicecode.Lifetime, err = cobra.Flags().GetString("cli-token-lifetime"); err != nil {
		return err
	}
	if _, ok := createapitoken.Lifetimes[polldevicecode.Lifetime]; !ok {
		return fmt.Errorf("--cli-token-lifetime must be one of 7d, 30d, 90d, 1y, never")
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
	// The files after the items: a note purged now frees its images in the same round.
	cleanup := func() {
		fillIndexes(ctx, db)
		purge := purgeitems.Process(ctx, db)
		purge.Run()
		if purge.HasErr() && ctx.Err() == nil {
			log.Printf("purge: %v", purge.GetErr())
		}
		files := purgefiles.Process(ctx, db, store)
		files.Run()
		if files.HasErr() && ctx.Err() == nil {
			log.Printf("purge files: %v", files.GetErr())
		}
		sessions := purgesessions.Process(ctx, db)
		sessions.Run()
		if sessions.HasErr() && ctx.Err() == nil {
			log.Printf("purge sessions and API tokens: %v", sessions.GetErr())
		}
		invites := purgeinvites.Process(ctx, db)
		invites.Run()
		if invites.HasErr() && ctx.Err() == nil {
			log.Printf("purge invites: %v", invites.GetErr())
		}
	}
	// At startup, then every hour: a server runs for weeks.
	go func() {
		cleanup()
		every(ctx, purgeInterval, cleanup)
	}()

	handler := api.New(db, store, origin, addUserMode)
	if web != "" {
		handler = withWeb(web, handler)
	}
	if onLoopback(published) {
		handler = withProxy(handler)
	}
	handler = withLog(handler)
	server := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       time.Minute,
	}

	failed := make(chan error, 2)
	go func() { failed <- server.ListenAndServe() }()
	log.Printf("listening on %s", addr)
	servers := []*http.Server{server}
	if mcpAddr != "" {
		// The API's handler, without the web app nor the proxy: the tools call it in process. Beside /mcp, the OAuth
		// endpoints, whose consent page counts the wrong passwords by address: behind the tunnel, its X-Forwarded-For.
		mux := http.NewServeMux()
		mux.Handle("/mcp", mcphttp.Handler(api.New(db, store, origin, addUserMode), cobra.Root().Version))
		oauth.Routes(mux, db)
		var mcpHandler http.Handler = mux
		if onLoopback(mcpPublished) {
			mcpHandler = withProxy(mcpHandler)
		}
		mcpHandler = withLog(mcpHandler)
		mcpServer := &http.Server{
			Addr:              mcpAddr,
			Handler:           mcpHandler,
			ReadHeaderTimeout: 5 * time.Second,
			// A tool can make several calls to the API, an export or an attached file move big bodies.
			ReadTimeout:  time.Minute,
			WriteTimeout: 5 * time.Minute,
			IdleTimeout:  time.Minute,
		}
		go func() { failed <- mcpServer.ListenAndServe() }()
		log.Printf("serving MCP on %s/mcp, with its OAuth", mcpAddr)
		servers = append(servers, mcpServer)
	}

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}

	// Not ctx: it is already canceled, and requests in progress need time to finish.
	shutdown, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	for _, server := range servers {
		if err := server.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	}
	log.Print("stopped")
	return nil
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

// fillIndexes indexes the notes no search or edit has indexed yet (noteindex.FillAll): the first time, every note.
func fillIndexes(ctx context.Context, db *bun.DB) {
	if err := noteindex.FillAll(ctx, db); err != nil && ctx.Err() == nil {
		log.Printf("index notes: %v", err)
	}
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
// one line per request would drown the logs, the app makes many.
func withLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)
		if took := time.Since(start); recorder.status >= 500 || took >= slowRequest {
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
// its index.html counts as a file, so /_nuxt/ gets the app, not the build's file list.
func withWeb(dir string, api http.Handler) http.Handler {
	files := http.FileServer(http.Dir(dir))
	mux := http.NewServeMux()
	mux.Handle("/api/", api)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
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
