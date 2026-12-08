package forknote

import (
	"context"
	"strings"
	"testing"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/createnote"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
	"github.com/cyril-fl/tide/v2/core/services/process/deleteitems"
	"github.com/cyril-fl/tide/v2/core/services/process/linknotes"
	"github.com/cyril-fl/tide/v2/core/services/process/listduplicates"
	"github.com/cyril-fl/tide/v2/core/services/process/patchnote"
	"github.com/cyril-fl/tide/v2/core/services/process/readitem"
	"github.com/cyril-fl/tide/v2/core/services/process/readneighbors"
	"github.com/cyril-fl/tide/v2/core/services/process/resolveitem"
	"github.com/cyril-fl/tide/v2/core/services/testaccount"
)

// A fork keeps its original's title: its number tells their paths apart, and [[links]] by title and the duplicates
// leave it out.
func TestFork(t *testing.T) {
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

	original := createnote.Process(ctx, tx, createnote.Input{Content: "# Recipe"})
	original.Run()
	if original.HasErr() {
		t.Fatalf("original: %v", original.GetErr())
	}
	fork := func(id string) string {
		t.Helper()
		process := Process(ctx, tx, Input{ID: id, Content: "# Recipe"})
		process.Run()
		if process.HasErr() {
			t.Fatalf("fork of %s: %v", id, process.GetErr())
		}
		return process.GetResult().ID
	}
	one, two := fork(original.GetResult().ID), fork(original.GetResult().ID)
	oneOne := fork(one)

	// Numbered in the family: the fork of the first is the third. Trashed, the second keeps its number: the next is the fourth.
	trash := deleteitems.Process(ctx, tx, domain.NOTE, []string{two})
	trash.Run()
	if trash.HasErr() {
		t.Fatalf("trash: %v", trash.GetErr())
	}
	four := fork(original.GetResult().ID)

	paths, err := domain.Paths(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{original.GetResult().ID: "/Recipe", one: "/Recipe@1", oneOne: "/Recipe@3", four: "/Recipe@4"} {
		if paths[id] != want {
			t.Errorf("path of %s = %q, want %q", id, paths[id], want)
		}
	}

	resolve := resolveitem.Process(ctx, tx, domain.NOTE, []string{"/Recipe", "/Recipe@4"})
	resolve.Run()
	if got := resolve.GetResult(); resolve.HasErr() || len(got) != 2 || got[0] != original.GetResult().ID || got[1] != four {
		t.Errorf("resolve = %v, %v; want the original then the fourth fork", got, resolve.GetErr())
	}
	if id, _, err := linknotes.Resolve(ctx, tx, "Recipe"); err != nil || id != original.GetResult().ID {
		t.Errorf("[[Recipe]] = %q, %v; want the original", id, err)
	}
	duplicates := listduplicates.Process(ctx, tx, false)
	duplicates.Run()
	if got := duplicates.GetResult(); duplicates.HasErr() || len(got) != 0 {
		t.Errorf("duplicates = %+v, %v; want none", got, duplicates.GetErr())
	}

	// The family from a fork of a fork: the original, the live forks, the one changed since its fork marked.
	text := "# Recipe\n\nmore salt"
	edit := patchnote.Process(ctx, tx, patchnote.Input{ID: oneOne, Content: &text})
	edit.Run()
	if edit.HasErr() {
		t.Fatalf("edit: %v", edit.GetErr())
	}
	family := readneighbors.Process(ctx, tx, oneOne)
	family.Run()
	if family.HasErr() {
		t.Fatalf("family: %v", family.GetErr())
	}
	got := map[string]readneighbors.Branch{}
	for _, branch := range family.GetResult().Family {
		got[branch.ID] = branch
	}
	if len(got) != 4 || got[oneOne].ForkOf != one || got[oneOne].Fork != 3 || !got[oneOne].Changed || got[one].Changed || got[original.GetResult().ID].Fork != 0 {
		t.Errorf("family = %+v; want the original, forks 1, 3 (changed, under 1) and 4", family.GetResult().Family)
	}
	if got[one].Behind || got[oneOne].Behind {
		t.Errorf("behind = %v, %v; want none, no original changed", got[one].Behind, got[oneOne].Behind)
	}

	// The first fork changed: its own fork is behind it.
	text = "# Recipe\n\nless sugar"
	edit = patchnote.Process(ctx, tx, patchnote.Input{ID: one, Content: &text})
	edit.Run()
	if edit.HasErr() {
		t.Fatalf("edit: %v", edit.GetErr())
	}
	family = readneighbors.Process(ctx, tx, oneOne)
	family.Run()
	for _, branch := range family.GetResult().Family {
		if branch.Behind != (branch.ID == oneOne) {
			t.Errorf("%s behind = %v; want only the fork of the first", branch.ID, branch.Behind)
		}
	}
	if mentions := family.GetResult().Mentions; len(mentions) != 0 {
		t.Errorf("mentions = %+v; want none, the family sharing the title", mentions)
	}
}

// A link names a fork Title@n, or Title@n! when a note is titled Title@n; a renamed fork by its title. The label says
// the number, and a link written before the fork is resolved once it is made.
func TestForkLinks(t *testing.T) {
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

	create := func(content string) string {
		t.Helper()
		process := createnote.Process(ctx, tx, createnote.Input{Content: content})
		process.Run()
		if process.HasErr() {
			t.Fatalf("create %q: %v", content, process.GetErr())
		}
		return process.GetResult().ID
	}
	fork := func(id, content string) string {
		t.Helper()
		process := Process(ctx, tx, Input{ID: id, Content: content})
		process.Run()
		if process.HasErr() {
			t.Fatalf("fork of %s: %v", id, process.GetErr())
		}
		return process.GetResult().ID
	}
	resolve := func(target, wantID, wantLabel string) {
		t.Helper()
		if id, label, err := linknotes.Resolve(ctx, tx, target); err != nil || id != wantID || label != wantLabel {
			t.Errorf("[[%s]] = %q %q, %v; want %q %q", target, id, label, err, wantID, wantLabel)
		}
	}

	original := create("# Tart")
	waiting := create("# Plan\n\n[[Tart@2]]")
	one := fork(original, "# Tart")
	renamed := fork(original, "# Tart without gluten")

	resolve("Tart", original, "Tart")
	resolve("tart@1", one, "Tart@1")
	resolve("Tart@1!", one, "Tart@1")
	resolve("Tart without gluten", renamed, "Tart without gluten@2")
	resolve("Tart without gluten@2", renamed, "Tart without gluten@2")
	resolve("Tart@9", "", "")

	// A note titled Tart@1: Tart@1 is it, Tart@1! the fork.
	literal := create("# Tart@1")
	resolve("Tart@1", literal, "Tart@1")
	resolve("Tart@1!", one, "Tart@1")

	// Written before the second fork was made, the link now points to it, labelled with its number.
	read := readitem.Process(ctx, tx, domain.NOTE, waiting)
	read.Run()
	if want := "[Tart without gluten@2](note:" + renamed + ")"; read.HasErr() || !strings.Contains(read.GetResult().Content, want) {
		t.Errorf("waiting note = %q, %v; want %q", read.GetResult().Content, read.GetErr(), want)
	}
}
