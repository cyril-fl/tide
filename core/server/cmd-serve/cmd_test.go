package cmdserve

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/process/readserversettings"
	"github.com/spf13/cobra"
)

func TestEvery(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var runs atomic.Int32
	done := make(chan struct{})
	go func() {
		every(ctx, time.Millisecond, func() { runs.Add(1) })
		close(done)
	}()

	deadline := time.After(5 * time.Second)
	for runs.Load() < 2 {
		select {
		case <-deadline:
			t.Fatal("the task did not run twice")
		case <-time.After(time.Millisecond):
		}
	}

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("every did not stop with its context")
	}
}

func TestWithWeb(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "_nuxt"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"200.html":       "app",
		"index.html":     "home",
		"app.js":         "js",
		"_nuxt/chunk.js": "chunk",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("api")) })
	var on atomic.Bool
	on.Store(true)
	handler := withWeb(dir, api, &on)

	for path, want := range map[string]string{
		"/api/me":         "api",
		"/app.js":         "js",
		"/notes/42":       "app",
		"/":               "home",
		"/_nuxt/":         "app",
		"/_nuxt":          "app",
		"/_nuxt/chunk.js": "chunk",
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if got := strings.TrimSpace(w.Body.String()); got != want {
			t.Errorf("%s: body = %q, want %q", path, got, want)
		}
	}

	// web_enabled off: the pages are gone, the API stays.
	on.Store(false)
	for path, want := range map[string]int{"/api/me": http.StatusOK, "/": http.StatusNotFound, "/app.js": http.StatusNotFound} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != want {
			t.Errorf("web off, %s: status %d, want %d", path, w.Code, want)
		}
	}
}

func TestWithProxy(t *testing.T) {
	handler := withProxy(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(r.RemoteAddr)) }))

	for name, test := range map[string]struct {
		forwarded []string
		want      string
	}{
		"no header":          {nil, "192.0.2.1:1234"},
		"one address":        {[]string{"100.64.0.2"}, "100.64.0.2:0"},
		"forged first entry": {[]string{"1.2.3.4, 100.64.0.2"}, "100.64.0.2:0"},
		"repeated header":    {[]string{"1.2.3.4", "100.64.0.3"}, "100.64.0.3:0"},
		"ipv6":               {[]string{"fd7a:115c::1"}, "[fd7a:115c::1]:0"},
		"empty":              {[]string{""}, "192.0.2.1:1234"},
	} {
		r := httptest.NewRequest(http.MethodPost, "/api/login", nil)
		for _, value := range test.forwarded {
			r.Header.Add("X-Forwarded-For", value)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if got := w.Body.String(); got != test.want {
			t.Errorf("%s: RemoteAddr = %q, want %q", name, got, test.want)
		}
	}
}

func TestOnLoopback(t *testing.T) {
	for addr, want := range map[string]bool{
		"127.0.0.1:8080": true,
		"localhost:8080": true,
		"[::1]:8080":     true,
		":8080":          false,
		"0.0.0.0:8080":   false,
		"100.64.0.1:80":  false,
		"8080":           false,
	} {
		if got := onLoopback(addr); got != want {
			t.Errorf("onLoopback(%q) = %v, want %v", addr, got, want)
		}
	}
}

func TestWithLog(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	slow := slowRequest
	slowRequest = 20 * time.Millisecond
	t.Cleanup(func() { slowRequest = slow })

	handler := withLog(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/fail":
			w.WriteHeader(http.StatusInternalServerError)
		case "/slow":
			time.Sleep(30 * time.Millisecond)
		}
		w.Write([]byte("ok"))
	}))
	tests := map[string]struct {
		path string
		want string
	}{
		"failed": {"/fail", "GET /fail 500 "},
		"slow":   {"/slow", "GET /slow 200 "},
		"normal": {"/fine", ""},
	}

	recent = errorLog{}
	t.Cleanup(func() { recent = errorLog{} })
	for name, test := range tests {
		logs.Reset()
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, test.path, nil))
		if test.want == "" && logs.Len() > 0 || !strings.Contains(logs.String(), test.want) {
			t.Errorf("%s: logged %q, want %q", name, logs.String(), test.want)
		}
	}
	// Only the failure is kept for the status row, not the slow request.
	if kept := recent.list(); len(kept) != 1 || !strings.HasPrefix(kept[0].Text, "GET /fail 500 ") {
		t.Errorf("kept %+v, want the failed request only", kept)
	}
}

// The log keeps the last keptErrors failures, the oldest first.
func TestErrorLog(t *testing.T) {
	var errs errorLog
	if got := errs.list(); got == nil || len(got) != 0 {
		t.Fatalf("empty list = %#v, want empty and not nil", got)
	}
	for i := range keptErrors + 5 {
		errs.add(time.Now(), strconv.Itoa(i))
	}
	got := errs.list()
	if len(got) != keptErrors || got[0].Text != "5" || got[len(got)-1].Text != strconv.Itoa(keptErrors+4) {
		t.Fatalf("kept %d, first %q, last %q", len(got), got[0].Text, got[len(got)-1].Text)
	}
}

// The flags are the first settings of a server that has none; a wrong value is refused before anything starts.
func TestReadOptionsInitialSettings(t *testing.T) {
	command := func(mcpAddr, mode, lifetime string) *cobra.Command {
		c := &cobra.Command{}
		for name, value := range map[string]string{
			"addr": ":8080", "origin": "", "web": "", "published": "", "mcp-addr": mcpAddr, "mcp-published": "",
			"add-user-mode": mode, "cli-token-lifetime": lifetime,
		} {
			c.Flags().String(name, value, "")
		}
		return c
	}

	opts, err := readOptions(command(":8081", "public", "7d"))
	if err != nil {
		t.Fatal(err)
	}
	if want := (domain.ServerSettings{McpEnabled: true, WebEnabled: true, AddUserMode: "public", CLITokenLifetime: "7d", InactiveAccounts: "never"}); opts.initial != want {
		t.Errorf("initial = %+v, want %+v", opts.initial, want)
	}
	if opts, _ = readOptions(command("", "invitation", "never")); opts.initial.McpEnabled {
		t.Error("mcp_enabled with no --mcp-addr, want false")
	}
	if _, err := readOptions(command("", "everyone", "7d")); !errors.Is(err, readserversettings.ErrInvalidAddUserMode) {
		t.Errorf("add-user-mode everyone: err = %v, want ErrInvalidAddUserMode", err)
	}
	if _, err := readOptions(command("", "public", "2w")); !errors.Is(err, readserversettings.ErrInvalidLifetime) {
		t.Errorf("cli-token-lifetime 2w: err = %v, want ErrInvalidLifetime", err)
	}
}
