package tagnotes

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/hashtag"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/createnote"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
	"github.com/cyril-fl/tide/v2/core/services/process/listversions"
	"github.com/cyril-fl/tide/v2/core/services/process/patchnote"
	"github.com/cyril-fl/tide/v2/core/services/process/readitem"
	"github.com/cyril-fl/tide/v2/core/services/testaccount"
)

// No DB needed: checkInput fails first and tagNotes is guarded, so a nil db is never touched.
func TestInvalidTag(t *testing.T) {
	process := Process(context.Background(), nil, Input{Notes: []string{"x"}, Add: []string{"no space"}})
	process.Run()

	if !errors.Is(process.GetErr(), hashtag.ErrInvalid) {
		t.Fatalf("err = %v, want %v", process.GetErr(), hashtag.ErrInvalid)
	}
}

func TestTagInAddAndRemove(t *testing.T) {
	process := Process(context.Background(), nil, Input{Notes: []string{"x"}, Add: []string{"Foo"}, Remove: []string{"foo"}})
	process.Run()

	if !errors.Is(process.GetErr(), hashtag.ErrInvalid) || !strings.Contains(process.GetErr().Error(), "Foo in both") {
		t.Fatalf("err = %v, want %v naming Foo", process.GetErr(), hashtag.ErrInvalid)
	}
}

func TestTag(t *testing.T) {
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

	note := func(content string) string {
		p := createnote.Process(ctx, tx, createnote.Input{Content: content})
		p.Run()
		if p.HasErr() {
			t.Fatalf("note: %v", p.GetErr())
		}
		return p.GetResult().ID
	}
	content := func(id string) string {
		p := readitem.Process(ctx, tx, domain.NOTE, id)
		p.Run()
		if p.HasErr() {
			t.Fatalf("read: %v", p.GetErr())
		}
		return p.GetResult().Content
	}

	plan := note("# Plan\n\nship it #go")
	same := note("# Same\n\nalready #old")
	locked := note("# Locked\n\ntext")
	yes := true
	lock := patchnote.Process(ctx, tx, patchnote.Input{ID: locked, Readonly: &yes})
	lock.Run()
	if lock.HasErr() {
		t.Fatalf("lock: %v", lock.GetErr())
	}

	// A dry run answers with the diff of each note and writes nothing, not even a version.
	dry := Process(ctx, tx, Input{Notes: []string{"/Plan", same}, Add: []string{"old"}, Remove: []string{"GO"}, DryRun: true})
	dry.Run()
	if d := dry.GetResult(); dry.HasErr() || len(d) != 2 || !slices.Equal(d[0].Tags, []string{"old"}) ||
		!slices.Equal(d[0].Diff, []string{"- ship it #go", "+ ship it", "+ ", "+ #old"}) || len(d[1].Diff) != 0 {
		t.Fatalf("dry run = %+v, %v", d, dry.GetErr())
	}
	if c := content(plan); c != "# Plan\n\nship it #go" {
		t.Fatalf("plan written by a dry run: %q", c)
	}
	versions := listversions.Process(ctx, tx, plan)
	versions.Run()
	if len(versions.GetResult()) != 0 {
		t.Fatalf("versions written by a dry run: %+v", versions.GetResult())
	}

	process := Process(ctx, tx, Input{Notes: []string{"/Plan", same, locked, "/Nowhere", "not-a-uuid"}, Add: []string{"old"}, Remove: []string{"GO"}})
	process.Run()
	if process.HasErr() {
		t.Fatalf("tag: %v", process.GetErr())
	}
	got := process.GetResult()
	if len(got) != 5 || got[0].ID != plan || got[0].Path != "/Plan" || !slices.Equal(got[0].Tags, []string{"old"}) || got[1].Error != "" {
		t.Fatalf("result = %+v", got)
	}
	for i, want := range []error{patchnote.ErrLocked, nil, nil} {
		if r := got[i+2]; r.Error == "" || r.ID != "" || want != nil && r.Error != want.Error() {
			t.Errorf("result %d = %+v, want an error %v", i+2, r, want)
		}
	}
	if c := content(plan); c != "# Plan\n\nship it\n\n#old" {
		t.Errorf("plan = %q", c)
	}
	if c := content(locked); c != "# Locked\n\ntext" {
		t.Errorf("locked note changed: %q", c)
	}

	// The note changed keeps its text before, even within a writing session; the one left as it was has none.
	for id, want := range map[string]int{plan: 1, same: 0} {
		versions := listversions.Process(ctx, tx, id)
		versions.Run()
		if versions.HasErr() || len(versions.GetResult()) != want {
			t.Errorf("versions of %s = %+v, %v; want %d", id, versions.GetResult(), versions.GetErr(), want)
		}
	}

	// #232: ops tag other notes in the same call, each seeing the ones before; a dry run writes none of them.
	other := note("# Other\n\ntext")
	ops := Input{Notes: []string{plan}, Add: []string{"A"}, Ops: []Op{{Notes: []string{other, plan}, Add: []string{"B"}}, {Notes: []string{plan}, Remove: []string{"A"}}}}
	for _, dryRun := range []bool{true, false} {
		ops.DryRun = dryRun
		process = Process(ctx, tx, ops)
		process.Run()
		got = process.GetResult()
		if process.HasErr() || len(got) != 4 || got[0].Op != nil || *got[1].Op != 0 || *got[2].Op != 0 || *got[3].Op != 1 ||
			!slices.Equal(got[1].Added, []string{"B"}) || !slices.Equal(got[3].Removed, []string{"A"}) || !slices.Equal(got[3].Tags, []string{"B", "old"}) {
			t.Fatalf("ops dry_run %v = %+v, %v", dryRun, got, process.GetErr())
		}
		if c, want := content(other), map[bool]string{true: "# Other\n\ntext", false: "# Other\n\ntext\n\n#B"}[dryRun]; c != want {
			t.Errorf("other after ops dry_run %v = %q, want %q", dryRun, c, want)
		}
	}
	invalid := Process(ctx, tx, Input{Ops: []Op{{Notes: []string{plan}, Add: []string{"no space"}}}})
	invalid.Run()
	if !errors.Is(invalid.GetErr(), hashtag.ErrInvalid) {
		t.Errorf("invalid tag in an op: err = %v", invalid.GetErr())
	}

	// #214: a stray ```(its opening one read as indented code) no longer hides the tags written after it.
	stray := note("# Markdown\n\n  \n    Code\n    ```\n{}\n```\n\n #Markdown #Code")
	process = Process(ctx, tx, Input{Notes: []string{stray}, Add: []string{"Ressource"}})
	process.Run()
	if got := process.GetResult(); process.HasErr() || got[0].Error != "" || !slices.Equal(got[0].Tags, []string{"Code", "Markdown", "Ressource"}) {
		t.Errorf("stray fence = %+v, %v", got, process.GetErr())
	}
}
