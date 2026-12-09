package cmdmcp

import (
	"context"
	"errors"
	"fmt"

	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var (
	errListAlone = errors.New("list takes no text nor filter")
	errBadList   = errors.New("list is recent, pinned, duplicates or same_path")
)

// filterArgs is the filters of search_notes, which tag_notes takes too: the names of tide search's flags.
type filterArgs struct {
	Text          string   `json:"text,omitempty" jsonschema:"in the title or content"`
	TextNot       string   `json:"text_not,omitempty" jsonschema:"lacking it, any case"`
	Tags          []string `json:"tags,omitempty" jsonschema:"all of them"`
	TagsAny       []string `json:"tags_any,omitempty" jsonschema:"one of them at least"`
	TagsNot       []string `json:"tags_not,omitempty" jsonschema:"none of them"`
	Folders       []string `json:"folders,omitempty" jsonschema:"subfolders included"`
	FoldersNot    []string `json:"folders_not,omitempty" jsonschema:"left out, subfolders included"`
	MaxLength     *int     `json:"max_length,omitempty" jsonschema:"at most N characters, title line included"`
	Untagged      bool     `json:"untagged,omitempty"`
	EditedBefore  string   `json:"edited_before,omitempty" jsonschema:"a day or RFC 3339 instant, oldest first"`
	EmptySections bool     `json:"empty_sections,omitempty" jsonschema:"headings left empty, listed"`
}

type searchArgs struct {
	filterArgs
	List   string `json:"list,omitempty" jsonschema:"instead of a search: recent (20 last changed), pinned (notes and folders), duplicates (same title), same_path (same title and folder)"`
	Limit  *int   `json:"limit,omitempty" jsonschema:"default 50, 0 for all"`
	Offset int    `json:"offset,omitempty"`
}

// filter is the filters as the client takes them.
func (args filterArgs) filter() apiclient.SearchFilter {
	return apiclient.SearchFilter{Text: args.Text, NotText: args.TextNot, TagsAll: args.Tags, TagsAny: args.TagsAny,
		TagsNone: args.TagsNot, Folders: args.Folders, FoldersNone: args.FoldersNot, MaxLength: args.MaxLength,
		Untagged: args.Untagged, UpdatedBefore: args.EditedBefore, EmptySections: args.EmptySections}
}

// searchPage is a page of matches and their total: those read, and the notes after them that may match. With list,
// the recent notes, the pinned items or the groups of duplicates instead, and how many.
type searchPage struct {
	Matches []apiclient.SearchnotesMatch    `json:"matches,omitempty"`
	Recent  []apiclient.ListrecentRecent    `json:"recent,omitempty"`
	Pinned  []apiclient.ListpinnedPinned    `json:"pinned,omitempty"`
	Groups  []apiclient.ListduplicatesGroup `json:"groups,omitempty"`
	Total   int                             `json:"total"`
}

func addSearchTools(server *mcp.Server, client *apiclient.ClientWithResponses, readOnly bool) {
	addTool(server, readOnly, &mcp.Tool{
		Name:        "search_notes",
		Annotations: reads(),
		Description: "Find notes by text and filters, all combined (folder with tags), with the line found and total; or list recent, pinned or duplicate titles.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args searchArgs) (*mcp.CallToolResult, searchPage, error) {
		if args.List != "" && args.filter().Filtered() {
			return nil, searchPage{}, errListAlone
		}
		switch args.List {
		case "":
		case "recent":
			recent, err := apiclient.Decode[[]apiclient.ListrecentRecent](client.GetApiRecent(ctx, nil))
			return nil, searchPage{Recent: recent, Total: len(recent)}, err
		case "pinned":
			pinned, err := apiclient.Decode[[]apiclient.ListpinnedPinned](client.GetApiPinned(ctx))
			return nil, searchPage{Pinned: pinned, Total: len(pinned)}, err
		case "duplicates", "same_path":
			groups, err := apiclient.Duplicates(ctx, client, args.List == "same_path")
			return nil, searchPage{Groups: groups, Total: len(groups)}, err
		default:
			return nil, searchPage{}, fmt.Errorf("%w: %q", errBadList, args.List)
		}
		params, err := apiclient.SearchParams(ctx, client, args.filter(), limitOf(args.Limit), args.Offset)
		if err != nil {
			return nil, searchPage{}, err
		}
		matches, total, err := apiclient.Paged[[]apiclient.SearchnotesMatch](client.GetApiSearch(ctx, params))
		return nil, searchPage{Matches: matches, Total: total}, err
	})
}
