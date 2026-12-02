// Package apiclient is the CLI's client of the API: client.gen.go is generated from docs/swagger.yaml by make openapi,
// this file keeps the server and the session of tide login.
package apiclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cyril-fl/tide/v2/config"
)

var (
	ErrNoSession = errors.New("not logged in: run " + config.Current.Name + " login")
	// ErrExpired is a 401 to the token of the session file: the token is gone from it, the server's URL stays.
	ErrExpired = errors.New("the session expired or was revoked: run " + config.Current.Name + " login")
	ErrTimeout = errors.New("the server did not answer in time")
)

// Timeout bounds a call to the API, so a server that goes silent does not freeze a command or the MCP; Transfer is
// the longer limit Long gives an import, an export or a file.
var Timeout, Transfer = 60 * time.Second, 10 * time.Minute

// New is the API client of every command: a call ends after Timeout, or at the deadline its ctx already has.
func New(server string, opts ...ClientOption) (*ClientWithResponses, error) {
	return NewClientWithResponses(server, append(opts, WithHTTPClient(doer{}))...)
}

// Long gives ctx the limit of a big transfer instead of Timeout.
func Long(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, Transfer)
}

// doer sends the calls; with a forget token, a 401 to it removes it from the session file and answers ErrExpired.
type doer struct{ forget string }

func (d doer) Do(req *http.Request) (*http.Response, error) {
	client := &http.Client{Timeout: Timeout}
	if _, ok := req.Context().Deadline(); ok {
		client = http.DefaultClient
	}
	response, err := client.Do(req)
	var netErr net.Error
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &netErr) && netErr.Timeout() {
		return nil, fmt.Errorf("%w (%s %s): %w", ErrTimeout, req.Method, req.URL.Path, err)
	}
	if err == nil && d.forget != "" && response.StatusCode == http.StatusUnauthorized {
		response.Body.Close()
		if err := Forget(d.forget); err != nil {
			return nil, err
		}
		return nil, ErrExpired
	}
	return response, err
}

// Session is the server and the session token of tide login, or of TIDE_URL and TIDE_SESSION.
type Session struct {
	URL   string `json:"url"`
	Token string `json:"token"`
	// fromEnv is a token of TIDE_SESSION: a 401 leaves the file alone, it holds another one.
	fromEnv bool
}

// SessionFile keeps the session, readable by the user only: the token opens the whole account. Read and logout take
// the one of config.File, which may be the old ~/.config/notes.
func SessionFile() (string, error) {
	dir, err := config.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "session.json"), nil
}

// Read takes TIDE_URL and TIDE_SESSION first, each on its own, for an agent that cannot run tide login where it
// runs, then the file; what is missing stays empty.
func Read() Session {
	session := readFile()
	if url := strings.TrimSpace(os.Getenv(config.Env("URL"))); url != "" {
		session.URL = url
	}
	if token := strings.TrimSpace(os.Getenv(config.Env("SESSION"))); token != "" {
		session.Token, session.fromEnv = token, true
	}
	return session
}

func readFile() Session {
	var session Session
	if file, err := config.File("session.json"); err == nil {
		if data, err := os.ReadFile(file); err == nil {
			_ = json.Unmarshal(data, &session)
		}
	}
	return session
}

// Forget removes token from the session file and keeps its server, for the next tide login; a file holding another
// token, of a newer login, stays as it is.
func Forget(token string) error {
	session := readFile()
	if session.Token == "" || session.Token != token {
		return nil
	}
	session.Token = ""
	return session.Save()
}

// Save writes the session to SessionFile, readable by the user only.
func (s Session) Save() error {
	file, err := SessionFile()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	// TODO: the old session of ~/.config/notes would come back after a logout, remove this with config.File's
	// fallback once the server is migrated to Tide.
	old, _ := config.File("session.json")
	if err := os.WriteFile(file, data, 0o600); err != nil {
		return err
	}
	if old != file {
		_ = os.Remove(old)
	}
	return nil
}

// Client talks to the session's server as its account, with opts after its own.
func (s Session) Client(opts ...ClientOption) (*ClientWithResponses, error) {
	switch {
	case s.URL == "":
		return nil, fmt.Errorf("%w <url>", ErrNoSession)
	case s.Token == "":
		return nil, ErrNoSession
	}
	forget := s.Token
	if s.fromEnv {
		forget = ""
	}
	return NewClientWithResponses(s.URL, append([]ClientOption{WithHTTPClient(doer{forget}), WithRequestEditorFn(func(ctx context.Context, req *http.Request) error {
		req.Header.Set("Authorization", "Bearer "+s.Token)
		return nil
	})}, opts...)...)
}

// Fail is the error of an answer the caller did not expect: the API's message, else the HTTP status.
func Fail(response *http.Response, body []byte) error {
	var failure RespondFailure
	if json.Unmarshal(body, &failure) == nil && failure.Error != "" {
		return errors.New(failure.Error)
	}
	return errors.New(response.Status)
}

// Deleted reads the answer of a DELETE: true when deleted, false when there was nothing to delete, which the batch
// commands skip. A server older than the CLI answers 204 instead of what it deleted.
func Deleted(response *http.Response, body []byte) (bool, error) {
	switch response.StatusCode {
	case http.StatusOK, http.StatusNoContent:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	}
	return false, Fail(response, body)
}
