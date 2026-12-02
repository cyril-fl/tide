package edittag

import (
	"context"
	"errors"
	"fmt"
	"github.com/cyril-fl/tide/v2/core/services/testaccount"
	"slices"
	"testing"
	"time"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/hashtag"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/createnote"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
	"github.com/cyril-fl/tide/v2/core/services/process/createtag"
	"github.com/cyril-fl/tide/v2/core/services/process/readitem"
)

// No DB needed: makeValues fails first and updateTag is guarded, so a nil db is never touched.
func TestBlankValues(t *testing.T) {
	for _, values := range [][2]string{{"", "go"}, {"go", "  "}} {
		process := Process(context.Background(), nil, values[0], values[1], false)
		process.Run()

		if !errors.Is(process.GetErr(), ErrNoValue) {
			t.Errorf("%q: err = %v, want %v", values, process.GetErr(), ErrNoValue)
		}
	}
}

func TestRename(t *testing.T) {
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

	// Unique per run so real data in the DB cannot collide.
	value := fmt.Sprintf("test-%d", time.Now().UnixNano())
	other := value + "-other"

	create := createtag.Process(ctx, tx, []string{value, other})
	create.Run()
	if create.HasErr() {
		t.Fatalf("create: %v", create.GetErr())
	}

	// Case-only rename, matched case-insensitively.
	upper := "TEST" + value[4:]
	rename := Process(ctx, tx, " "+value+" ", upper, false)
	rename.Run()
	if rename.HasErr() {
		t.Fatalf("rename: %v", rename.GetErr())
	}
	if got := rename.GetResult(); string(got.Value) != upper || got.ID == "" {
		t.Errorf("rename result = %+v, want value %s with ID", got, upper)
	}

	note := createnote.Process(ctx, tx, createnote.Input{Content: "du #" + other + " ici"})
	note.Run()
	if note.HasErr() {
		t.Fatalf("note: %v", note.GetErr())
	}
	renamedTo := other + "-renamed"
	inText := Process(ctx, tx, other, renamedTo, false)
	inText.Run()
	if inText.HasErr() {
		t.Fatalf("rename in text: %v", inText.GetErr())
	}
	read := readitem.Process(ctx, tx, domain.NOTE, note.GetResult().ID)
	read.Run()
	if got := read.GetResult(); got.Content != "du #"+renamedTo+" ici" || !slices.Equal(got.Tags, []string{renamedTo}) {
		t.Errorf("after rename: %+v, %v", got, read.GetErr())
	}
	other = renamedTo

	invalid := Process(ctx, tx, value, "a b", false)
	invalid.Run()
	if !errors.Is(invalid.GetErr(), hashtag.ErrInvalid) {
		t.Errorf("invalid: err = %v, want %v", invalid.GetErr(), hashtag.ErrInvalid)
	}

	unknown := Process(ctx, tx, value+"-unknown", "x", false)
	unknown.Run()
	if !errors.Is(unknown.GetErr(), ErrNotFound) {
		t.Errorf("unknown: err = %v, want %v", unknown.GetErr(), ErrNotFound)
	}

	// The renamed note keeps its text before in its history.
	if n, err := tx.NewSelect().Table("note_versions").Where("item_id = ?", note.GetResult().ID).Count(ctx); n != 1 || err != nil {
		t.Errorf("versions after rename = %d, %v; want 1", n, err)
	}

	// Merge: the tag folds into an existing one, a note carrying both keeps it once.
	from, into := value+"-from", value+"-into"
	alone := createnote.Process(ctx, tx, createnote.Input{Content: "a #" + from})
	alone.Run()
	both := createnote.Process(ctx, tx, createnote.Input{Content: "b #" + from + " #" + into})
	both.Run()
	if alone.HasErr() || both.HasErr() {
		t.Fatalf("merge notes: %v, %v", alone.GetErr(), both.GetErr())
	}
	merge := Process(ctx, tx, from, into, true)
	merge.Run()
	if merge.HasErr() || string(merge.GetResult().Value) != into {
		t.Fatalf("merge: %+v, %v", merge.GetResult(), merge.GetErr())
	}
	for id, want := range map[string]string{alone.GetResult().ID: "a #" + into, both.GetResult().ID: "b #" + into} {
		read := readitem.Process(ctx, tx, domain.NOTE, id)
		read.Run()
		if got := read.GetResult(); got.Content != want || !slices.Equal(got.Tags, []string{into}) {
			t.Errorf("after merge: %q %v, want %q", got.Content, got.Tags, want)
		}
	}
	gone, err := domain.BlindTags(ctx, []string{from})
	if err != nil {
		t.Fatal(err)
	}
	if n, err := tx.NewSelect().Table("tags").Where("value_hash = ?", gone[0]).Count(ctx); n != 0 || err != nil {
		t.Errorf("merged tag left: %d, %v", n, err)
	}

	// Last: the unique violation aborts the transaction.
	collision := Process(ctx, tx, other, value, false)
	collision.Run()
	if !errors.Is(collision.GetErr(), ErrAlreadyExists) {
		t.Errorf("collision: err = %v, want %v", collision.GetErr(), ErrAlreadyExists)
	}
}

// A dry run answers like the real call, with the notes and their diff, and leaves the tag and the texts as they were.
func TestDryRun(t *testing.T) {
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

	value := fmt.Sprintf("dry-%d", time.Now().UnixNano())
	note := createnote.Process(ctx, tx, createnote.Input{Content: "# Dry\n\nabout #" + value + " here"})
	note.Run()
	if note.HasErr() {
		t.Fatalf("note: %v", note.GetErr())
	}

	dry := Process(ctx, tx, value, value+"-new", false).DryRun()
	dry.Run()
	if dry.HasErr() || string(dry.GetResult().Value) != value+"-new" {
		t.Fatalf("dry run: %+v, %v", dry.GetResult(), dry.GetErr())
	}
	got := dry.GetNotes()
	want := []string{"- about #" + value + " here", "+ about #" + value + "-new here"}
	if len(got) != 1 || got[0].ID != note.GetResult().ID || got[0].Path != "/Dry" || !slices.Equal(got[0].Diff, want) {
		t.Fatalf("notes = %+v, want the diff %q", got, want)
	}

	read := readitem.Process(ctx, tx, domain.NOTE, note.GetResult().ID)
	read.Run()
	if c := read.GetResult().Content; c != "# Dry\n\nabout #"+value+" here" {
		t.Errorf("note written by a dry run: %q", c)
	}
	if n, err := tx.NewSelect().Table("note_versions").Where("item_id = ?", note.GetResult().ID).Count(ctx); n != 0 || err != nil {
		t.Errorf("versions after a dry run = %d, %v", n, err)
	}
	hashes, err := domain.BlindTags(ctx, []string{value, value + "-new"})
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []int64{1, 0} {
		if n, err := tx.NewSelect().Table("tags").Where("value_hash = ?", hashes[i]).Count(ctx); n != want || err != nil {
			t.Errorf("tags %d after a dry run = %d, %v; want %d", i, n, err, want)
		}
	}
}
