package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/activity"
)

// The journal names the client of a token: the MCP servers by their header, then the kind of the token.
func TestTokenSource(t *testing.T) {
	for label, test := range map[string]struct {
		header, kind string
		oauth        bool
		want         string
	}{
		"CLI login":        {"", domain.TokenCLI, false, activity.CLI},
		"tide mcp":         {activity.MCP, domain.TokenCLI, false, activity.MCP},
		"OAuth":            {"", domain.TokenAPI, true, activity.MCP},
		"script":           {"", domain.TokenAPI, false, activity.API},
		"MCP with a token": {activity.MCP, domain.TokenAPI, false, activity.MCP},
	} {
		r := httptest.NewRequest("GET", "/api/notes", nil)
		r.Header.Set(activity.Header, test.header)
		if got := tokenSource(r, test.kind, test.oauth); got != test.want {
			t.Errorf("%s: %q, want %q", label, got, test.want)
		}
	}
}

// The cookie of before the rename to Tide still logs in; the new one wins when both are sent.
func TestTokenOldCookie(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/me", nil)
	r.AddCookie(&http.Cookie{Name: "notes_session", Value: "old"})
	if token := Token(r); token != "old" {
		t.Errorf("notes_session: Token = %q, want old", token)
	}
	r.AddCookie(&http.Cookie{Name: Cookie, Value: "new"})
	if token := Token(r); token != "new" || Cookie != "tide_session" {
		t.Errorf("both: Token = %q, Cookie = %q; want new, tide_session", token, Cookie)
	}
}
