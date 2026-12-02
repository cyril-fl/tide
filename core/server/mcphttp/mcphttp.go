package mcphttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"

	cmdmcp "github.com/cyril-fl/tide/cli/cmd-mcp"
	"github.com/cyril-fl/tide/cli/services/apiclient"
	"github.com/cyril-fl/tide/config"
	"github.com/cyril-fl/tide/core/api/services/auth"
	"github.com/cyril-fl/tide/core/server/oauth"
	"github.com/cyril-fl/tide/core/services/activity"
	"github.com/cyril-fl/tide/core/services/process/createapitoken"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Handler serves the tools over streamable HTTP to an agent that cannot run tide mcp where it runs (the Claude app
// calls from Anthropic's cloud): each request acts for the account of its API token, "Authorization: Bearer notes_…",
// the tools calling api in process with it; an OAuth access token is one too. Without a valid API token, 401 with
// where to sign in (oauth.Challenge): a session token is refused too, only an API token can be revoked alone and is
// kept off the account's routes. A read-only token gets the reading tools only.
func Handler(api http.Handler, version string) http.Handler {
	options := &mcp.StreamableHTTPOptions{
		// No session kept between requests: each one carries its token, and a restart loses nothing.
		Stateless:    true,
		JSONResponse: true,
		// The token authenticates every request, so a DNS rebinding page gains nothing; and a tunnel or proxy on this
		// machine (Tailscale Funnel, cloudflared) forwards from the loopback with the public Host, which this would refuse.
		DisableLocalhostProtection: true,
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		// localhost: the API's guard takes this Host for this machine.
		client, err := apiclient.NewClientWithResponses("http://localhost", apiclient.WithHTTPClient(inProcess{api}),
			apiclient.WithRequestEditorFn(func(_ context.Context, req *http.Request) error {
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set(activity.Header, activity.MCP)
				return nil
			}))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		ok, readOnly := strings.HasPrefix(token, createapitoken.Prefix), false
		if ok {
			ok, readOnly = valid(r.Context(), client)
		}
		if !ok {
			w.Header().Set("WWW-Authenticate", oauth.Challenge(r))
			http.Error(w, "an API token of the account is required: Authorization: Bearer notes_…, or sign in with OAuth", http.StatusUnauthorized)
			return
		}

		server := mcp.NewServer(&mcp.Implementation{Name: config.Current.Name, Title: config.Title(), Version: version}, &mcp.ServerOptions{Instructions: cmdmcp.Instructions(readOnly)})
		cmdmcp.AddTools(server, client, readOnly)
		mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, options).ServeHTTP(w, r)
	})
}

// valid asks the API whether the token is known and unexpired, before any tool: the client learns it at connection.
// The answer tells a read-only token too.
func valid(ctx context.Context, client *apiclient.ClientWithResponses) (ok, readOnly bool) {
	response, err := client.GetApiMe(ctx)
	if err != nil {
		return false, false
	}
	response.Body.Close()
	return response.StatusCode == http.StatusOK, response.Header.Get(auth.ReadOnlyHeader) == "true"
}

// inProcess runs the API's handler for the client's requests, without a round trip through the network.
type inProcess struct {
	api http.Handler
}

func (p inProcess) Do(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	p.api.ServeHTTP(w, r)
	return w.Result(), nil
}
