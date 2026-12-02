// Package cmdmcp serves the account's notes to an agent over MCP, a client of the API like the rest of the CLI:
// the rules (titles, tags, links, trash, encryption) are those of the server.
package cmdmcp

import (
	"context"
	"net/http"

	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/cyril-fl/tide/v2/config"
	skillsext "github.com/modelcontextprotocol/go-sdk/extensions/skills"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
)

const clientHeader, clientMCP = "Tide-Client", "mcp"

// Serve speaks MCP on stdin and stdout: nothing else may be printed there.
func Serve(cobra *cobra.Command, _ []string) error {
	// The account is the session's, as for every client of the API: the handlers act for it.
	// The journal of the account names the MCP, not the CLI whose login it uses.
	// activity.Header and activity.MCP, spelled out: the CLI links no kernel (TestClientHeader keeps them in step).
	client, err := apiclient.Read().Client(apiclient.WithRequestEditorFn(func(_ context.Context, req *http.Request) error {
		req.Header.Set(clientHeader, clientMCP)
		return nil
	}))
	if err != nil {
		return err
	}
	server := mcp.NewServer(&mcp.Implementation{Name: config.Current.Name, Title: config.Title(), Version: cobra.Root().Version}, Options(false))
	AddTools(server, client, false)
	return server.Run(cobra.Context(), &mcp.StdioTransport{})
}

// AddTools gives the server the tools acting through client, for the account of its session, and the skills; the
// reading ones only when readOnly.
func AddTools(server *mcp.Server, client *apiclient.ClientWithResponses, readOnly bool) {
	addSearchTools(server, client, readOnly)
	addNoteTools(server, client, readOnly)
	addFolderTools(server, client, readOnly)
	addTagTools(server, client, readOnly)
	addFileTools(server, client, readOnly)
	addSnippetTools(server, client, readOnly)
	addAccountSkillTools(server, client, readOnly)
	addSavedSearchTools(server, client, readOnly)
	addSkills(server, client, readOnly)
}

// Options are the server's: the instructions, and the Skills over MCP extension that addSkills serves.
func Options(readOnly bool) *mcp.ServerOptions {
	capabilities := &mcp.ServerCapabilities{} // the others inferred from what is added
	capabilities.AddExtension(skillsext.ExtensionID, nil)
	return &mcp.ServerOptions{Instructions: Instructions(readOnly), Capabilities: capabilities}
}
