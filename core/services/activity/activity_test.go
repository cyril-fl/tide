package activity_test

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/activity"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/createfolder"
	"github.com/cyril-fl/tide/v2/core/services/process/createnote"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
	"github.com/cyril-fl/tide/v2/core/services/process/deleteitems"
	"github.com/cyril-fl/tide/v2/core/services/process/importnotes"
	"github.com/cyril-fl/tide/v2/core/services/process/patchnote"
	"github.com/cyril-fl/tide/v2/core/services/process/replacenotes"
	"github.com/cyril-fl/tide/v2/core/services/silo"
	"github.com/cyril-fl/tide/v2/core/services/testaccount"
	"github.com/uptrace/bun"
)

// setup gives an account in a rolled-back transaction, its ctx coming from the web app.
func setup(t *testing.T) (context.Context, bun.Tx) {
	t.Helper()
	ctx := context.Background()
	env := postgrey.NewEnvironment()
	env.ReadEnv()
	db := env.Connect()
	t.Cleanup(func() { db.Close() })
	schema := createschema.Process(ctx, db)
	schema.Run()
	if schema.HasErr() {
		t.Fatalf("create schema: %v", schema.GetErr())
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tx.Rollback() })
	ctx, savepoint := testaccount.New(t, ctx, tx)
	return activity.WithSource(ctx, activity.App), savepoint
}

// journal is the account's entries, oldest first; those of one transaction share their time, by kind.
func journal(t *testing.T, ctx context.Context, tx bun.Tx) []domain.Activity {
	t.Helper()
	var entries []domain.Activity
	if err := tx.NewSelect().Model(&entries).Where("user_id = ?", domain.UserID(ctx)).Order("at", "kind").Scan(ctx); err != nil {
		t.Fatal(err)
	}
	return entries
}

func note(t *testing.T, ctx context.Context, tx bun.Tx, content, parentID string) domain.Item {
	t.Helper()
	process := createnote.Process(ctx, tx, createnote.Input{Content: content, ParentID: parentID})
	process.Run()
	if process.HasErr() {
		t.Fatal(process.GetErr())
	}
	return process.GetResult()
}

func TestWrite(t *testing.T) {
	ctx, tx := setup(t)

	// The server's own rounds and the nested processes have no source: nothing is written.
	for _, quiet := range []context.Context{domain.WithUser(context.Background(), domain.UserID(ctx)), activity.Quiet(ctx)} {
		if err := activity.Write(quiet, tx, activity.Entry{Kind: activity.Create, Title: "x"}); err != nil {
			t.Fatal(err)
		}
	}
	if entries := journal(t, ctx, tx); len(entries) != 0 {
		t.Fatalf("without a source: %d entries, want none", len(entries))
	}

	created := note(t, ctx, tx, "# Secret plan", "")
	entries := journal(t, ctx, tx)
	if len(entries) != 1 || entries[0].Kind != activity.Create || entries[0].ItemID != created.ID || entries[0].Source != activity.App || entries[0].Title != "Secret plan" {
		t.Fatalf("entries = %+v, want the create of %s from the app", entries, created.ID)
	}
	var stored string
	if err := tx.NewRaw("SELECT title FROM activities WHERE id = ?", entries[0].ID).Scan(ctx, &stored); err != nil || stored == "Secret plan" {
		t.Fatalf("stored title %q, %v: want it sealed", stored, err)
	}
}

// A failed action leaves no entry: it is written in the action's transaction.
func TestFailedActionWritesNothing(t *testing.T) {
	ctx, tx := setup(t)
	process := createnote.Process(ctx, tx, createnote.Input{Content: "# Lost", ParentID: "00000000-0000-0000-0000-000000000000"})
	process.Run()
	if !process.HasErr() {
		t.Fatal("a note under an unknown folder was created")
	}
	if entries := journal(t, ctx, tx); len(entries) != 0 {
		t.Fatalf("entries = %+v, want none", entries)
	}
}

func TestEditsMergeBySession(t *testing.T) {
	ctx, tx := setup(t)
	created := note(t, ctx, tx, "# Draft", "")
	edit := func(ctx context.Context, content string) {
		t.Helper()
		process := patchnote.Process(ctx, tx, patchnote.Input{ID: created.ID, Content: &content})
		process.Run()
		if process.HasErr() {
			t.Fatal(process.GetErr())
		}
	}

	edit(ctx, "# Draft\none")
	edit(ctx, "# Final\ntwo")
	edits := func() []domain.Activity {
		var found []domain.Activity
		for _, entry := range journal(t, ctx, tx) {
			if entry.Kind == activity.Edit {
				found = append(found, entry)
			}
		}
		return found
	}
	if got := edits(); len(got) != 1 || got[0].Title != "Final" {
		t.Fatalf("two saves: %+v, want one edit titled Final", got)
	}

	// Another client is another entry; a save after the pause starts a new one.
	edit(activity.WithSource(ctx, activity.CLI), "# Final\nthree")
	if _, err := tx.NewRaw("UPDATE activities SET at = at - interval '31 minutes' WHERE user_id = ?", domain.UserID(ctx)).Exec(ctx); err != nil {
		t.Fatal(err)
	}
	edit(ctx, "# Final\nfour")
	if got := edits(); len(got) != 3 {
		t.Fatalf("edits = %+v, want 3: the app's, the CLI's, the app's after the pause", got)
	}
}

// An import, a replace and a folder trashed are one entry each, not one per note.
func TestBatchesAreOneEntry(t *testing.T) {
	ctx, tx := setup(t)
	imported := importnotes.Process(ctx, tx, silo.NewMemory(), importnotes.Input{Dir: fstest.MapFS{
		"a.md": {Data: []byte("# Alpha\nold")}, "b.md": {Data: []byte("# Beta\nold")},
	}})
	imported.Run()
	if imported.HasErr() {
		t.Fatal(imported.GetErr())
	}
	replace := replacenotes.Process(ctx, tx, replacenotes.Input{Find: "old", Replace: "new"})
	replace.Run()
	if replace.HasErr() {
		t.Fatal(replace.GetErr())
	}
	folder := createfolder.Process(activity.Quiet(ctx), tx, createfolder.Input{Title: "Box"})
	folder.Run()
	if folder.HasErr() {
		t.Fatal(folder.GetErr())
	}
	note(t, activity.Quiet(ctx), tx, "# Inside", folder.GetResult().ID)
	trash := deleteitems.Process(ctx, tx, domain.FOLDER, []string{folder.GetResult().ID})
	trash.Run()
	if trash.HasErr() {
		t.Fatal(trash.GetErr())
	}

	entries := journal(t, ctx, tx)
	want := []domain.Activity{
		{Kind: activity.Delete, Title: "Box", ItemID: folder.GetResult().ID},
		{Kind: activity.Import, Count: 2},
		{Kind: activity.Replace, Count: 2, Title: "old → new"},
	}
	if len(entries) != len(want) {
		t.Fatalf("entries = %+v, want %d", entries, len(want))
	}
	for i, entry := range entries {
		if entry.Kind != want[i].Kind || entry.Count != want[i].Count || entry.Title != want[i].Title || entry.ItemID != want[i].ItemID {
			t.Errorf("entry %d = %+v, want %+v", i, entry, want[i])
		}
	}
}
