package cmdmcp

import (
	"context"
	"fmt"
	"reflect"
	"strings"

	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// pageSize is how many results a list gives when the agent names no limit: a common word or a flat folder holds
// thousands of notes, megabytes an agent cannot read.
const pageSize = 50

// limitOf is the limit an agent asked, pageSize when it named none, 0 (all) for a negative one.
func limitOf(asked *int) int {
	if asked == nil {
		return pageSize
	}
	return max(*asked, 0)
}

// argTypes leaves "null" out of the type of a list or an optional number, which an agent never sends: bytes of the
// tool list the model reads at every request.
var argTypes = map[reflect.Type]*jsonschema.Schema{
	reflect.TypeFor[[]string](): {Type: "array", Items: &jsonschema.Schema{Type: "string"}},
	reflect.TypeFor[*int]():     {Type: "integer"},
}

// schemaOf is the input schema of a tool taking In.
func schemaOf[In any]() *jsonschema.Schema {
	schema, err := jsonschema.For[In](&jsonschema.ForOptions{TypeSchemas: argTypes})
	if err != nil {
		panic(err) // a type of the code, caught by the tests
	}
	return schema
}

// addTool adds tool to server, unless readOnly and the tool changes something: its annotations tell it.
func addTool[In, Out any](server *mcp.Server, readOnly bool, tool *mcp.Tool, handler mcp.ToolHandlerFor[In, Out]) {
	if readOnly && !tool.Annotations.ReadOnlyHint {
		return
	}
	if tool.InputSchema == nil {
		tool.InputSchema = schemaOf[In]()
	}
	mcp.AddTool(server, tool, func(ctx context.Context, request *mcp.CallToolRequest, args In) (*mcp.CallToolResult, Out, error) {
		result, out, err := handler(ctx, request, args)
		return result, out, kindHint(err)
	})
}

// handlers are the tools' handlers, acting through the client of the session.
type handlers struct {
	client *apiclient.ClientWithResponses
}

// kindHint names the tool for a path of the other kind, which the API only tells as text: without it an agent takes
// the path for wrong and searches for it.
func kindHint(err error) error {
	switch {
	case err == nil:
		return nil
	case strings.HasSuffix(err.Error(), "is a folder, not a note"):
		return fmt.Errorf("%w: use list_folder", err)
	case strings.HasSuffix(err.Error(), "is a note, not a folder"):
		return fmt.Errorf("%w: use read_notes", err)
	}
	return err
}

// reads marks a tool that changes nothing, so a client runs it without asking. Every tool stays in the account's notes.
func reads() *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: new(false)}
}

// writes marks a tool that changes the notes: destructive when it deletes or overwrites (the client asks first, though
// the trash and the history keep what it took), idempotent when calling it again with the same arguments changes nothing more.
func writes(destructive, idempotent bool) *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{DestructiveHint: &destructive, IdempotentHint: idempotent, OpenWorldHint: new(false)}
}

// page is domain.Page, which the CLI cannot import: limit items from offset, all of them from offset when limit is 0.
func page[T any](list []T, limit, offset int) []T {
	offset = min(offset, len(list))
	if limit == 0 || limit > len(list)-offset {
		return list[offset:]
	}
	return list[offset : offset+limit]
}

// editedAt is the API's updated_at, which a note never edited lacks: its version is then created_at.
func editedAt(updated *string, created string) string {
	if updated == nil {
		return created
	}
	return *updated
}

// resolveFolder keeps "" as "": the API reads it as the root.
func resolveFolder(ctx context.Context, client *apiclient.ClientWithResponses, ref string) (string, error) {
	if ref == "" {
		return "", nil
	}
	return apiclient.Resolve(ctx, client, apiclient.FOLDER, ref)
}
