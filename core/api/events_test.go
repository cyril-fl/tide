package api

import (
	"bufio"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/cyril-fl/tide/v2/core/api/services/events"
)

// TestEvents: a write of the account reaches its stream with the name of the app that made it; a read, or a write of
// another account, does not.
func TestEvents(t *testing.T) {
	c := newClient(t)
	other := c.other(t)
	var note item
	c.do("POST", "/api/notes", `{"content":"# `+unique("note")+`"}`, http.StatusCreated, &note)
	server := httptest.NewServer(c.handler)
	t.Cleanup(server.Close)

	response, err := http.Get(server.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { response.Body.Close() })
	if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("GET /api/events: %d %s", response.StatusCode, response.Header.Get("Content-Type"))
	}
	lines := make(chan string)
	go func() {
		scanner := bufio.NewScanner(response.Body)
		for scanner.Scan() {
			if line, ok := strings.CutPrefix(scanner.Text(), "data: "); ok {
				lines <- line
			}
		}
		_ = scanner.Err() // the stream closed at the end of the test
	}()

	send := func(c *client, method, path, body, client string) {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Host = "localhost:8080"
		r.Header.Set(events.ClientHeader, client)
		w := httptest.NewRecorder()
		c.handler.ServeHTTP(w, r)
		if w.Code >= 400 {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
	}
	send(other, "POST", "/api/folders", `{"title":"`+unique("other")+`"}`, "other")
	send(c, "POST", "/api/notes/read", `{"notes":["`+note.ID+`"]}`, "read")
	send(c, "POST", "/api/folders", `{"title":"`+unique("mine")+`"}`, "app")

	select {
	case got := <-lines:
		if got != "app" {
			t.Errorf("event = %q, want app: only the account's writes reach its stream", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no event after a write")
	}
}
