// Package events tells the open web apps of an account that its notes changed, so they read them again: an agent
// working through the MCP or the CLI shows its changes live. Every write goes through the API, so the API is the one
// to tell, not the base.
package events

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/cyril-fl/tide/v2/core/api/services/auth"
	"github.com/cyril-fl/tide/v2/core/domain"
)

// ClientHeader names the app that sent a request: its own changes come back with its name, and it skips them.
const ClientHeader = "Tide-Client"

// ping keeps the stream open through proxies that close a silent connection.
const ping = 25 * time.Second

// subscribers are the open streams of each account. Package-wide: the API and the MCP over HTTP each build their own
// handler in the same process, and a change made through one must reach the streams of the other.
var subscribers = struct {
	sync.Mutex
	byUser map[string]map[chan string]bool
}{byUser: map[string]map[chan string]bool{}}

func subscribe(user string) (chan string, func()) {
	// A few events wait while the stream writes; beyond, the app reads again anyway.
	events := make(chan string, 16)
	subscribers.Lock()
	defer subscribers.Unlock()
	if subscribers.byUser[user] == nil {
		subscribers.byUser[user] = map[chan string]bool{}
	}
	subscribers.byUser[user][events] = true
	return events, func() {
		subscribers.Lock()
		defer subscribers.Unlock()
		delete(subscribers.byUser[user], events)
		if len(subscribers.byUser[user]) == 0 {
			delete(subscribers.byUser, user)
		}
	}
}

// publish tells the streams of user that client changed something; a full stream misses it, never blocks the write.
func publish(user, client string) {
	subscribers.Lock()
	defer subscribers.Unlock()
	for events := range subscribers.byUser[user] {
		select {
		case events <- client:
		default:
		}
	}
}

// New runs next, then tells the account's streams when the request changed something: a write that succeeded.
// It goes after auth, which puts the account in the context.
func New(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user := domain.UserID(r.Context())
		if user == "" || auth.Reads(r) || r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		recorder := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)
		if recorder.status < 400 {
			publish(user, r.Header.Get(ClientHeader))
		}
	})
}

// Handler streams the account's changes as server-sent events, one "data: <client>" each, until the app leaves.
//
//	@Summary	The account's changes, live (server-sent events)
//	@Tags		notes
//	@Produce	text/event-stream
//	@Success	200	{string}	string	"data: <the Tide-Client header of the change>"
//	@Failure	401	{object}	respond.Failure
//	@Router		/api/events [get]
func Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The server cuts a request at 30 s: a stream lives as long as the app.
		controller := http.NewResponseController(w)
		if err := controller.SetWriteDeadline(time.Time{}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_ = controller.SetReadDeadline(time.Time{})
		events, stop := subscribe(domain.UserID(r.Context()))
		defer stop()

		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Accel-Buffering", "no") // nginx would hold the events back
		ticker := time.NewTicker(ping)
		defer ticker.Stop()
		// A first line sends the headers at once: the app knows the stream is open.
		message := ": open\n\n"
		for {
			if _, err := fmt.Fprint(w, message); err != nil || controller.Flush() != nil {
				return
			}
			select {
			case <-r.Context().Done():
				return
			case client := <-events:
				message = fmt.Sprintf("data: %s\n\n", client)
			case <-ticker.C:
				message = ": ping\n\n"
			}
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

// Unwrap lets http.ResponseController reach the real writer: the import, the export and the stream lift their deadlines.
func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
