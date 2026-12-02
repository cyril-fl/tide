// Package activity writes the journal of the accounts (domain.Activity): what each did, on which item, from which
// client. The processes a client calls write it in their own transaction; the server's rounds and the admin's commands
// have no source and write nothing.
package activity

import (
	"context"
	"slices"
	"time"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/secret"
	"github.com/uptrace/bun"
)

// The clients an entry comes from: the web app's session, the CLI's login (tide and tide mcp), an OAuth connection
// (the MCP over HTTP), or an API token (a script, or an agent given one).
const (
	App = "app"
	CLI = "cli"
	MCP = "mcp"
	API = "api"
)

// The kinds of an entry.
const (
	Create       = "create"
	Edit         = "edit"
	Rename       = "rename"
	Move         = "move"
	Delete       = "delete"
	Restore      = "restore"
	EmptyTrash   = "empty_trash"
	Import       = "import"
	Replace      = "replace"
	Login        = "login"
	TokenCreated = "token_created"
	TokenDeleted = "token_deleted"
)

// EditPause ends an edit's entry: the saves of a note from one client, each less than EditPause after the last, are
// one entry, else autosave would write one per keystroke pause.
const EditPause = 30 * time.Minute

// Header tells the API a request comes from an MCP server (tide mcp, the MCP over HTTP), not the CLI or a script.
const Header = "Tide-Client"

type sourceKey struct{}

// WithSource gives ctx the client its request comes from: the processes it runs write their entries from it.
func WithSource(ctx context.Context, source string) context.Context {
	return context.WithValue(ctx, sourceKey{}, source)
}

// Quiet is ctx for a process nested in another that writes its own entry: an import does not write each note it creates.
func Quiet(ctx context.Context) context.Context {
	return WithSource(ctx, "")
}

// Source is the client of ctx, "" without one.
func Source(ctx context.Context) string {
	source, _ := ctx.Value(sourceKey{}).(string)
	return source
}

// Entry is what a process did: Kind on the item ItemID titled Title, or on Count notes.
type Entry struct {
	Kind   string
	ItemID string
	Title  string
	Count  int
}

// Items is one entry of kind per item; with asked, of those items only: a folder's subtree, trashed or restored with
// it, is not listed.
func Items(kind string, items []domain.Item, asked ...string) []Entry {
	entries := []Entry{}
	for _, item := range items {
		if len(asked) == 0 || slices.Contains(asked, item.ID) {
			entries = append(entries, Entry{Kind: kind, ItemID: item.ID, Title: string(item.Title)})
		}
	}
	return entries
}

// Write adds entries for the account of ctx, from its source, in db: the action's transaction, so a failed action
// leaves none. Nothing without a source.
func Write(ctx context.Context, db bun.IDB, entries ...Entry) error {
	source, userID := Source(ctx), domain.UserID(ctx)
	if source == "" || len(entries) == 0 {
		return nil
	}
	rows := make([]domain.Activity, len(entries))
	for i, entry := range entries {
		title, err := seal(userID, entry.Title)
		if err != nil {
			return err
		}
		rows[i] = domain.Activity{UserID: userID, Kind: entry.Kind, ItemID: entry.ItemID, Title: title, Count: entry.Count, Source: source}
	}
	_, err := db.NewInsert().Model(&rows).Exec(ctx)
	return err
}

// Edited notes a save of the note itemID, now titled title: it moves the entry of the same note and client saved less
// than EditPause ago to now, or adds one.
func Edited(ctx context.Context, db bun.IDB, itemID, title string) error {
	source, userID := Source(ctx), domain.UserID(ctx)
	if source == "" {
		return nil
	}
	sealed, err := seal(userID, title)
	if err != nil {
		return err
	}
	result, err := db.NewUpdate().Model((*domain.Activity)(nil)).
		Set("at = current_timestamp, title = ?", sealed).
		Where("user_id = ? AND kind = ? AND item_id = ? AND source = ?", userID, Edit, itemID, source).
		Where("at > current_timestamp - make_interval(secs => ?)", EditPause.Seconds()).
		Exec(ctx)
	if err != nil {
		return err
	}
	if moved, err := result.RowsAffected(); err != nil || moved > 0 {
		return err
	}
	return Write(ctx, db, Entry{Kind: Edit, ItemID: itemID, Title: title})
}

// seal leaves an untitled note's title empty, written NULL.
func seal(userID, title string) (secret.Text, error) {
	if title == "" {
		return "", nil
	}
	return secret.Seal(userID, title)
}
