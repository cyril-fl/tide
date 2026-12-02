package mcphttp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/cyril-fl/tide/v2/cli/services/apiclient/apitest"
	"github.com/cyril-fl/tide/v2/config"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/process/createapitoken"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// bearer sends a token with every request of the MCP client, as a connector of the Claude app does.
type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(r)
}

// note is the part of a note tool's answer the test reads.
type note struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// call runs a tool and decodes its structured answer into out, failing the test on an error.
func call(t *testing.T, agent *mcp.ClientSession, name string, args map[string]any, out any) {
	t.Helper()
	result, err := agent.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if result.IsError {
		t.Fatalf("%s: %v", name, result.Content[0].(*mcp.TextContent).Text)
	}
	data, _ := json.Marshal(result.StructuredContent)
	if err := json.Unmarshal(data, out); err != nil {
		t.Fatalf("%s: %v: %s", name, err, data)
	}
}

// TestHandler serves the tools over HTTP for an API token only, and acts for its account.
func TestHandler(t *testing.T) {
	ctx, tx := apitest.Serve(t)
	api, err := url.Parse(os.Getenv(config.Env("URL")))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(Handler(httputil.NewSingleHostReverseProxy(api), "test"))
	t.Cleanup(server.Close)

	newToken := func(name string) (string, string) {
		process := createapitoken.Process(ctx, tx, createapitoken.Input{Name: name})
		process.Run()
		if process.HasErr() {
			t.Fatal(process.GetErr())
		}
		return process.GetResult().Token, process.GetResult().APIToken.ID
	}
	token, _ := newToken("phone")
	expired, expiredID := newToken("expired")
	if _, err := tx.NewUpdate().Model((*domain.APIToken)(nil)).Set("expires_at = now() - interval '1 minute'").Where("id = ?", expiredID).Exec(ctx); err != nil {
		t.Fatal(err)
	}
	revoked, revokedID := newToken("revoked")
	if _, err := tx.NewDelete().Model((*domain.APIToken)(nil)).Where("id = ?", revokedID).Exec(ctx); err != nil {
		t.Fatal(err)
	}

	for name, token := range map[string]string{
		"none": "", "session": os.Getenv(config.Env("SESSION")), "unknown": createapitoken.Prefix + "nope",
		"expired": expired, "revoked": revoked,
	} {
		request, _ := http.NewRequest(http.MethodPost, server.URL, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Accept", "application/json, text/event-stream")
		response, err := (&http.Client{Transport: bearer(token)}).Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s token: %d, want 401", name, response.StatusCode)
		}
		if want := `Bearer resource_metadata="http://` + request.URL.Host + `/.well-known/oauth-protected-resource"`; response.Header.Get("WWW-Authenticate") != want {
			t.Errorf("%s token: WWW-Authenticate = %q, want %q", name, response.Header.Get("WWW-Authenticate"), want)
		}
	}

	transport := &mcp.StreamableClientTransport{Endpoint: server.URL, HTTPClient: &http.Client{Transport: bearer(token)}}
	agent, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(context.Background(), transport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { agent.Close() })
	var created note
	var read struct{ Notes []note }
	call(t, agent, "create_item", map[string]any{"content": "# From the phone"}, &created)
	call(t, agent, "read_notes", map[string]any{"notes": []string{"/From the phone"}}, &read)
	if len(read.Notes) != 1 || read.Notes[0].ID != created.ID || read.Notes[0].Title != "From the phone" {
		t.Errorf("read_notes = %+v, want %+v", read, created)
	}
}

// A read-only token gets the reading tools only.
func TestHandlerReadOnly(t *testing.T) {
	ctx, tx := apitest.Serve(t)
	api, err := url.Parse(os.Getenv(config.Env("URL")))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(Handler(httputil.NewSingleHostReverseProxy(api), "test"))
	t.Cleanup(server.Close)
	process := createapitoken.Process(ctx, tx, createapitoken.Input{Name: "reader", ReadOnly: true})
	process.Run()
	if process.HasErr() {
		t.Fatal(process.GetErr())
	}

	transport := &mcp.StreamableClientTransport{Endpoint: server.URL, HTTPClient: &http.Client{Transport: bearer(process.GetResult().Token)}}
	agent, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(context.Background(), transport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { agent.Close() })
	tools, err := agent.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tool := range tools.Tools {
		if !tool.Annotations.ReadOnlyHint {
			t.Errorf("read-only token: %s is listed, it writes", tool.Name)
		}
		names[tool.Name] = true
	}
	if !names["read_notes"] || !names["search_notes"] || names["create_item"] {
		t.Errorf("read-only tools = %v, want read_notes and search_notes, not create_item", names)
	}
}
