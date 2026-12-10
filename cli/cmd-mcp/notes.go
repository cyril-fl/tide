package cmdmcp

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/cyril-fl/tide/v2/cli/services/forkmerge"
	"github.com/cyril-fl/tide/v2/core/services/hashtag"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var (
	errEditMode = errors.New("give one of content, title, old, section or restore_version, or pin or lock alone; merge with content or alone")
	errEditTags = errors.New("tags go with content: tag_notes adds or removes them alone")
)

// note is what the read and the writes answer, the content left out when the agent did not ask for it.
type note struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Path      string   `json:"path"`
	Content   string   `json:"content,omitempty"`
	Length    *int     `json:"length,omitempty"`    // the whole content's characters, given by read_notes
	Truncated *bool    `json:"truncated,omitempty"` // a pointer: false is said too, by read_notes
	Tags      []string `json:"tags"`                // [] rather than left out: the agent sees the note has none
	Readonly  bool     `json:"readonly,omitempty"`
	ForkOf    string   `json:"fork_of,omitempty"` // a fork: its original's uuid
	Base      string   `json:"base,omitempty"`    // a fork: its original's text it was made from, given by read_notes
	CreatedAt string   `json:"created_at"`
	UpdatedAt string   `json:"updated_at,omitempty"`
}

// batchNote is a note of read_notes: what all the notes share is left to batch.Common.
type batchNote struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Path      string   `json:"path,omitempty"` // left out when batch.Common.Folder holds it
	Name      string   `json:"name,omitempty"` // the last part of the path, when Common.Folder is given and it is not the title
	Content   string   `json:"content,omitempty"`
	Length    *int     `json:"length,omitempty"`
	Truncated *bool    `json:"truncated,omitempty"`
	Tags      []string `json:"tags"`
	Readonly  bool     `json:"readonly,omitempty"`
	ForkOf    string   `json:"fork_of,omitempty"`
	Base      string   `json:"base,omitempty"`
	CreatedAt string   `json:"created_at,omitempty"`
	UpdatedAt string   `json:"updated_at,omitempty"`
}

// batchCommon is what every note of a batch of several has alike, said once.
type batchCommon struct {
	Folder    string `json:"folder,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

// batch is the notes of read_notes, with the fields they share factored.
type batch struct {
	Common batchCommon `json:"common"`
	Notes  []batchNote `json:"notes"`
}

// factor builds the batch: a field every note of several gives alike moves to Common, the notes keep the others.
func factor(read []note) batch {
	out := batch{Notes: make([]batchNote, 0, len(read))}
	for _, n := range read {
		out.Notes = append(out.Notes, batchNote{ID: n.ID, Title: n.Title, Path: n.Path, Content: n.Content, Length: n.Length, Truncated: n.Truncated,
			Tags: n.Tags, Readonly: n.Readonly, ForkOf: n.ForkOf, Base: n.Base, CreatedAt: n.CreatedAt, UpdatedAt: n.UpdatedAt})
	}
	if len(read) < 2 {
		return out
	}
	folder := func(path string) string { return path[:max(strings.LastIndex(path, "/"), 0)] + "/" }
	same := func(of func(note) string) bool {
		return !slices.ContainsFunc(read, func(n note) bool { return of(n) != of(read[0]) })
	}
	if same(func(n note) string { return folder(n.Path) }) {
		out.Common.Folder = folder(read[0].Path)
		for i, n := range read {
			out.Notes[i].Path = ""
			if name := n.Path[strings.LastIndex(n.Path, "/")+1:]; name != n.Title {
				out.Notes[i].Name = name
			}
		}
	}
	if same(func(n note) string { return n.CreatedAt }) {
		out.Common.CreatedAt = read[0].CreatedAt
		for i := range out.Notes {
			out.Notes[i].CreatedAt = ""
		}
	}
	if same(func(n note) string { return n.UpdatedAt }) {
		out.Common.UpdatedAt = read[0].UpdatedAt
		for i := range out.Notes {
			out.Notes[i].UpdatedAt = ""
		}
	}
	return out
}

type notesArgs struct {
	Notes    []string `json:"notes" jsonschema:"50 at most"`
	Truncate int      `json:"truncate,omitempty" jsonschema:"only the start of each, cut at a line or word end; truncated says so"`
}

type editArgs struct {
	Note    string   `json:"note"`
	Content string   `json:"content,omitempty" jsonschema:"the new markdown, replacing all of it"`
	Tags    []string `json:"tags,omitempty" jsonschema:"tags added to content"`
	Title   string   `json:"title,omitempty" jsonschema:"its new title"`
	Old     string   `json:"old,omitempty" jsonschema:"an exact text, found once unless all"`
	New     string   `json:"new,omitempty" jsonschema:"replaces old or the section's body; empty deletes it"`
	All     bool     `json:"all,omitempty" jsonschema:"replace every occurrence of old"`
	Section string   `json:"section,omitempty" jsonschema:"a heading whose body becomes new"`
	Pin     *bool    `json:"pin,omitempty" jsonschema:"true pins, false unpins"`
	Lock    *bool    `json:"lock,omitempty" jsonschema:"true locks, false unlocks"`
	// RestoreVersion is saved as a restore, like the app's and edit note --restore-version: the text replaced is kept.
	RestoreVersion string `json:"restore_version,omitempty" jsonschema:"a version's uuid from note_history"`
	Merge          bool   `json:"merge,omitempty" jsonschema:"a fork into its original, content as the merged text; conflicts write nothing"`
}

// partEdit is a note changed, answered without its content: the agent knows what it sent. Replaced counts the
// occurrences of old or the section changed.
type partEdit struct {
	note
	Replaced int `json:"replaced,omitempty"`
}

type replaceArgs struct {
	Find       string   `json:"find" jsonschema:"plain text, case kept"`
	Replace    string   `json:"replace" jsonschema:"empty to delete it"`
	Folders    []string `json:"folders,omitempty" jsonschema:"only their notes, subfolders included; every note when empty"`
	FoldersNot []string `json:"folders_not,omitempty" jsonschema:"their notes left out, subfolders included"`
	DryRun     bool     `json:"dry_run,omitempty" jsonschema:"only count"`
}

type historyArgs struct {
	Note    string `json:"note"`
	Version string `json:"version,omitempty" jsonschema:"a version's uuid; the list when empty"`
}

// history is the list of versions, their texts left out, or the one version asked with its text.
type history struct {
	Versions []apiclient.DomainNoteVersion `json:"versions,omitempty"`
	Version  *apiclient.DomainNoteVersion  `json:"version,omitempty"`
}

type linksArgs struct {
	Note string `json:"note,omitempty" jsonschema:"every broken link when empty"`
}

// links joins a note to the others, the note itself left out (read_notes reads it), or lists the broken links of every note.
type links struct {
	Links     []apiclient.ReadneighborsLinked   `json:"links,omitempty"`
	Backlinks []apiclient.ReadneighborsLinked   `json:"backlinks,omitempty"`
	Neighbors []apiclient.ReadneighborsNeighbor `json:"neighbors,omitempty"`
	Broken    []apiclient.ListbrokenlinksLink   `json:"broken,omitempty"`
}

// TODO: no rebase nor unmerge on the MCP (tide rebase, tide unmerge do them), add them once an agent needs it.
func addNoteTools(server *mcp.Server, client *apiclient.ClientWithResponses, readOnly bool) {
	h := handlers{client}
	addTool(server, readOnly, &mcp.Tool{
		Name:        "read_notes",
		Annotations: reads(),
		Description: "Read notes in the order asked, with tags and length, what they share said once.",
	}, h.readNotes)

	addTool(server, readOnly, &mcp.Tool{
		Name:        "edit_note",
		Annotations: writes(true, false),
		Description: "Change a note's whole content, a passage (old or section), title, pin or lock, restore a version or merge a fork; answers it without content.",
	}, h.editNote)

	addTool(server, readOnly, &mcp.Tool{
		Name:        "replace_notes",
		Annotations: writes(true, false),
		Description: "Replace a text in every note, or those of some folders, in one transaction; Advanced plan.",
	}, h.replaceNotes)

	addTool(server, readOnly, &mcp.Tool{
		Name:        "note_history",
		Annotations: reads(),
		Description: "List a note's earlier texts, newest first, or read one.",
	}, h.noteHistory)

	addTool(server, readOnly, &mcp.Tool{
		Name:        "note_links",
		Annotations: reads(),
		Description: "List a note's links, backlinks and the notes sharing its tags; without a note, the broken links.",
	}, h.noteLinks)
}

func (h handlers) readNotes(ctx context.Context, _ *mcp.CallToolRequest, args notesArgs) (*mcp.CallToolResult, batch, error) {
	// One request for the batch, the preview cut on the server: the agent may be far over Tailscale (#210).
	found, err := apiclient.Decode[[]apiclient.ReadnotesNote](h.client.PostApiNotesRead(ctx, apiclient.ReadnotesBody{Notes: args.Notes, MaxChars: &args.Truncate}))
	if err != nil {
		return nil, batch{}, err
	}
	read := make([]note, 0, len(found))
	for _, f := range found {
		n, _ := readNote(apiclient.ReaditemResult{Item: f.Item, Path: f.Path, Content: f.Content, Readonly: f.Readonly, Tags: f.Tags}, nil)
		n.Length, n.Truncated = &f.Length, &f.Truncated
		// The base only in a full read, the one a merge works from: a preview would carry the original's whole text.
		if n.ForkOf = apiclient.Deref(f.ForkOf); n.ForkOf != "" && args.Truncate == 0 {
			origin, err := apiclient.Decode[apiclient.ReadforkResult](h.client.GetApiNotesIdFork(ctx, f.Item.Id))
			if err != nil {
				return nil, batch{}, err
			}
			n.Base = origin.Base
		}
		read = append(read, n)
	}
	return nil, factor(read), nil
}

func (h handlers) editNote(ctx context.Context, _ *mcp.CallToolRequest, args editArgs) (*mcp.CallToolResult, partEdit, error) {
	part := args.Title+args.Old+args.Section != ""
	modes := len(slices.DeleteFunc([]bool{args.Content != "", part, args.RestoreVersion != ""}, func(set bool) bool { return !set }))
	if args.Merge {
		if part || args.RestoreVersion != "" || args.Pin != nil || args.Lock != nil || len(args.Tags) > 0 {
			return nil, partEdit{}, errEditMode
		}
		merged, err := h.merge(ctx, args.Note, args.Content)
		return nil, partEdit{note: merged}, err
	}
	// The server refuses more than one of title, old and section.
	if modes > 1 || modes == 0 && args.Pin == nil && args.Lock == nil {
		return nil, partEdit{}, errEditMode
	}
	if args.Content == "" && len(args.Tags) > 0 {
		return nil, partEdit{}, errEditTags
	}
	id, err := apiclient.Resolve(ctx, h.client, apiclient.NOTE, args.Note)
	if err != nil {
		return nil, partEdit{}, err
	}
	// Pin and lock go in the same PATCH as the content, which the API saves in one transaction, as edit note does.
	input := apiclient.EditnoteBody{Pinned: args.Pin, Readonly: args.Lock}
	if part {
		edited, err := h.editPart(ctx, id, input, args)
		return nil, edited, err
	}
	switch {
	case args.RestoreVersion != "":
		version, err := apiclient.Version(ctx, h.client, id, args.RestoreVersion)
		if err != nil {
			return nil, partEdit{}, err
		}
		content, restore := apiclient.Deref(version.Content), true
		input.Content, input.Restore = &content, &restore
	case args.Content != "":
		input.Content = &args.Content
		// PATCH makes the tags exactly those given, the content's #tags kept with them: tags add, as in create_item.
		if len(args.Tags) > 0 {
			tags := append(hashtag.Parse(args.Content), args.Tags...)
			input.Tags = &tags
		}
	}
	edited, err := readNote(apiclient.Decode[apiclient.ReaditemResult](h.client.PatchApiNotesId(ctx, id, input)))
	edited.Content = "" // the agent has just sent it, or it asked a version it read
	return nil, partEdit{note: edited}, err
}

// merge brings fork ref into its original through the server, as tide merge does: content as is when given, else the
// merge of both, its conflicts listed in the error with nothing written. The fork is trashed when the account's
// after_merge is delete, kept otherwise: an agent cannot be asked.
func (h handlers) merge(ctx context.Context, ref, content string) (note, error) {
	id, err := apiclient.Resolve(ctx, h.client, apiclient.NOTE, ref)
	if err != nil {
		return note{}, err
	}
	sides, err := forkmerge.Read(ctx, h.client, id)
	if err != nil {
		return note{}, err
	}
	if content == "" {
		var merged apiclient.CreatemergeMerged
		if content, merged, err = forkmerge.Merge(ctx, h.client, sides, apiclient.Fork); err != nil {
			return note{}, err
		}
		if merged.Conflicts > 0 {
			return note{}, fmt.Errorf("%d conflict(s), nothing written: give the resolved text as content with merge\n%s", merged.Conflicts, forkmerge.Conflicts(merged.Parts))
		}
	}
	me, err := apiclient.Decode[apiclient.DomainUser](h.client.GetApiMe(ctx))
	if err != nil {
		return note{}, err
	}
	trash := me.AfterMerge == "delete"
	original, err := readNote(apiclient.Decode[apiclient.ReaditemResult](h.client.PostApiNotesIdMerge(ctx, id, apiclient.ForknoteMergeBody{
		Content: content, Base: apiclient.Deref(sides.Fork.Content), UpdatedAt: forkmerge.Version(sides.Origin.Item), Trash: &trash,
	})))
	original.Content = ""
	return original, err
}

// editPart changes a passage of note id, its title, old or section, then its pin and lock in input.
func (h handlers) editPart(ctx context.Context, id string, input apiclient.EditnoteBody, args editArgs) (partEdit, error) {
	// A passage goes after an unlock and before a lock, so a lock given with it does not refuse it.
	if args.Lock != nil && !*args.Lock {
		if _, err := apiclient.Decode[apiclient.ReaditemResult](h.client.PatchApiNotesId(ctx, id, input)); err != nil {
			return partEdit{}, err
		}
		input = apiclient.EditnoteBody{}
	}
	given := func(value string) *string {
		if value == "" {
			return nil
		}
		return &value
	}
	edited, err := editText(ctx, h.client, id, apiclient.EditnotetextInput{Title: given(args.Title), Old: given(args.Old), Section: given(args.Section), New: given(args.New), All: &args.All})
	if err != nil || input.Pinned == nil && input.Readonly == nil {
		return edited, err
	}
	edited.note, err = readNote(apiclient.Decode[apiclient.ReaditemResult](h.client.PatchApiNotesId(ctx, id, input)))
	edited.Content = ""
	return edited, err
}

func (h handlers) replaceNotes(ctx context.Context, _ *mcp.CallToolRequest, args replaceArgs) (*mcp.CallToolResult, apiclient.ReplacenotesResult, error) {
	body := apiclient.ReplacenotesInput{Find: args.Find, Replace: args.Replace, DryRun: &args.DryRun}
	var err error
	if body.Folders, err = apiclient.FolderIDs(ctx, h.client, args.Folders); err != nil {
		return nil, apiclient.ReplacenotesResult{}, err
	}
	if body.FoldersNone, err = apiclient.FolderIDs(ctx, h.client, args.FoldersNot); err != nil {
		return nil, apiclient.ReplacenotesResult{}, err
	}
	result, err := apiclient.Decode[apiclient.ReplacenotesResult](h.client.PostApiReplace(ctx, body))
	result.Matches = nil // the excerpts are for the app's list: the counts are enough here
	return nil, result, err
}

func (h handlers) noteHistory(ctx context.Context, _ *mcp.CallToolRequest, args historyArgs) (*mcp.CallToolResult, history, error) {
	id, err := apiclient.Resolve(ctx, h.client, apiclient.NOTE, args.Note)
	if err != nil {
		return nil, history{}, err
	}
	if args.Version == "" {
		versions, err := apiclient.Decode[[]apiclient.DomainNoteVersion](h.client.GetApiNotesIdVersions(ctx, id))
		return nil, history{Versions: versions}, err
	}
	version, err := apiclient.Decode[apiclient.DomainNoteVersion](h.client.GetApiNotesIdVersionsVersion(ctx, id, args.Version))
	if err != nil {
		return nil, history{}, err
	}
	return nil, history{Version: &version}, nil
}

func (h handlers) noteLinks(ctx context.Context, _ *mcp.CallToolRequest, args linksArgs) (*mcp.CallToolResult, links, error) {
	if args.Note == "" {
		broken, err := apiclient.Decode[[]apiclient.ListbrokenlinksLink](h.client.GetApiLinksBroken(ctx))
		return nil, links{Broken: broken}, err
	}
	id, err := apiclient.Resolve(ctx, h.client, apiclient.NOTE, args.Note)
	if err != nil {
		return nil, links{}, err
	}
	result, err := apiclient.Decode[apiclient.ReadneighborsResult](h.client.GetApiNotesIdNeighbors(ctx, id))
	if err != nil {
		return nil, links{}, err
	}
	return nil, links{Links: result.Links, Backlinks: result.Backlinks, Neighbors: result.Neighbors}, nil
}

// editText changes a part of the text of a note, answered without its content.
func editText(ctx context.Context, client *apiclient.ClientWithResponses, ref string, input apiclient.EditnotetextInput) (partEdit, error) {
	id, err := apiclient.Resolve(ctx, client, apiclient.NOTE, ref)
	if err != nil {
		return partEdit{}, err
	}
	result, err := apiclient.Decode[apiclient.EditnotetextResult](client.PatchApiNotesIdText(ctx, id, input))
	if err != nil {
		return partEdit{}, err
	}
	edited, err := readNote(result.Note, nil)
	edited.Content = ""
	return partEdit{note: edited, Replaced: result.Replaced}, err
}

// readNote turns the note the API answers into what the agent reads.
func readNote(result apiclient.ReaditemResult, err error) (note, error) {
	if err != nil {
		return note{}, err
	}
	return note{
		ID:        result.Item.Id,
		Title:     result.Item.Title,
		Path:      result.Path,
		Content:   apiclient.Deref(result.Content),
		Tags:      append([]string{}, apiclient.Deref(result.Tags)...),
		Readonly:  apiclient.Deref(result.Readonly),
		ForkOf:    apiclient.Deref(result.ForkOf),
		CreatedAt: result.Item.CreatedAt,
		UpdatedAt: editedAt(result.Item.UpdatedAt, result.Item.CreatedAt),
	}, nil
}
