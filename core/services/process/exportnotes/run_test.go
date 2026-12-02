package exportnotes

import (
	"context"
	"errors"
	"fmt"
	"github.com/cyril-fl/tide/v2/core/services/testaccount"
	"slices"
	"testing"
	"time"

	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/createfolder"
	"github.com/cyril-fl/tide/v2/core/services/process/createnote"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
)

func TestExportNotes(t *testing.T) {
	ctx := context.Background()
	env := postgrey.NewEnvironment()
	env.ReadEnv()
	db := env.Connect()
	defer db.Close()

	schema := createschema.Process(ctx, db)
	schema.Run()
	if schema.HasErr() {
		t.Fatalf("create schema: %v", schema.GetErr())
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	ctx, tx = testaccount.New(t, ctx, tx)

	folder := func(title, parent string) string {
		create := createfolder.Process(ctx, tx, createfolder.Input{Title: title, ParentID: parent})
		create.Run()
		if create.HasErr() {
			t.Fatalf("folder %q: %v", title, create.GetErr())
		}
		return create.GetResult().ID
	}
	note := func(content, parent string) string {
		create := createnote.Process(ctx, tx, createnote.Input{Content: content, ParentID: parent})
		create.Run()
		if create.HasErr() {
			t.Fatalf("note %q: %v", content, create.GetErr())
		}
		return create.GetResult().ID
	}

	// Unique per run: the dev database may hold anything at the root.
	root := folder(fmt.Sprintf("export-%d", time.Now().UnixNano()), "")
	sub := folder("Sous/dossier", root)
	note("# Courses\n\ndu pain", root)
	milk := note("# courses\n\ndu lait", root)
	// One transaction gives both the same created_at: the second is made younger, as two requests would.
	if _, err := tx.NewUpdate().Table("items").Set("created_at = created_at + interval '1 second'").Where("id = ?", milk).Exec(ctx); err != nil {
		t.Fatal(err)
	}
	note("voir [[Courses]]", sub)

	export := Process(ctx, tx, root)
	export.Run()
	if export.HasErr() {
		t.Fatalf("export: %v", export.GetErr())
	}

	want := []File{
		{Path: "Sous-dossier", Dir: true},
		// Ambiguous, the link stays waiting: exported as typed.
		{Path: "Sous-dossier/voir Courses.md", Content: "voir [[Courses]]"},
		{Path: "Courses.md", Content: "# Courses\n\ndu pain"},
		{Path: "courses (2).md", Content: "# courses\n\ndu lait"},
	}
	if got := withoutIDs(t, export.GetResult()); !slices.Equal(got, want) {
		t.Errorf("files = %+v, want %+v", got, want)
	}

	// A selection: the folders with what they hold, at the top of the export.
	selection := Process(ctx, tx, "", sub, milk)
	selection.Run()
	if selection.HasErr() {
		t.Fatalf("export the selection: %v", selection.GetErr())
	}
	want = []File{
		{Path: "Sous-dossier", Dir: true},
		{Path: "Sous-dossier/voir Courses.md", Content: "voir [[Courses]]"},
		{Path: "courses.md", Content: "# courses\n\ndu lait"},
	}
	if got := withoutIDs(t, selection.GetResult()); !slices.Equal(got, want) {
		t.Errorf("selection = %+v, want %+v", got, want)
	}
	unknown := Process(ctx, tx, "", milk, "00000000-0000-0000-0000-000000000000")
	unknown.Run()
	if !errors.Is(unknown.GetErr(), ErrNotFound) {
		t.Errorf("export of a missing item: err = %v, want ErrNotFound", unknown.GetErr())
	}

	missing := Process(ctx, tx, "00000000-0000-0000-0000-000000000000")
	missing.Run()
	if !missing.HasErr() {
		t.Error("export of a missing folder: want an error")
	}
}

// withoutIDs checks every folder and note has its id and date, then clears them for a comparison of the rest.
func withoutIDs(t *testing.T, files []File) []File {
	t.Helper()
	out := slices.Clone(files)
	for i, file := range out {
		if file.ID == "" || file.Modified.IsZero() {
			t.Errorf("%s: id %q, modified %v", file.Path, file.ID, file.Modified)
		}
		out[i].ID, out[i].Modified = "", time.Time{}
	}
	return out
}

func TestFileName(t *testing.T) {
	cases := map[string]string{"Idées": "Idées", "a/b": "a-b", ".env": "env", "  ": "untitled", "": "untitled"}
	for title, want := range cases {
		if got := fileName(title); got != want {
			t.Errorf("fileName(%q) = %q, want %q", title, got, want)
		}
	}
}
