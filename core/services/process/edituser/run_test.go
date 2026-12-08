package edituser

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/adduser"
	"github.com/cyril-fl/tide/v2/core/services/process/createfile"
	"github.com/cyril-fl/tide/v2/core/services/process/createfolder"
	"github.com/cyril-fl/tide/v2/core/services/process/createnote"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
	"github.com/cyril-fl/tide/v2/core/services/silo"
	"github.com/cyril-fl/tide/v2/core/services/testaccount"
)

// No DB needed: checkInput fails first and updateUser is guarded, so a nil db is never touched.
func TestInvalidInput(t *testing.T) {
	text := func(s string) *string { return &s }
	days := func(n int) *int { return &n }
	tests := []struct {
		input Input
		want  error
	}{
		{Input{Locale: text("")}, ErrInvalidLocale},
		{Input{Locale: text("de")}, ErrInvalidLocale},
		{Input{Locale: text("FR")}, ErrInvalidLocale},
		{Input{Theme: text("blue")}, ErrInvalidTheme},
		{Input{Theme: text("dark")}, ErrInvalidTheme},
		{Input{ColorMode: text("dim")}, ErrInvalidColorMode},
		{Input{View: text("table")}, ErrInvalidView},
		{Input{Sort: text("size")}, ErrInvalidSort},
		{Input{Sort: text("title,-title")}, ErrInvalidSort},
		{Input{AfterMerge: text("later")}, ErrInvalidAfterMerge},
		{Input{Plan: text("max")}, ErrInvalidPlan},
		{Input{TrashRetentionDays: days(-1)}, ErrInvalidRetention},
		{Input{TrashRetentionDays: days(MaxRetentionDays + 1)}, ErrInvalidRetention},
		{Input{NeighborsLimit: days(30)}, ErrInvalidNeighbors},
		{Input{QuickNoteDraft: text(strings.Repeat("a", MaxQuickNoteDraft+1))}, ErrInvalidQuickDraft},
		{Input{Name: text(" ")}, adduser.ErrNoName},
		{Input{Snippets: &[]domain.Snippet{{Name: " ", Content: "x"}}}, ErrInvalidSnippet},
		{Input{Snippets: &[]domain.Snippet{{Name: "big", Content: string(make([]byte, MaxSnippetSize+1))}}}, ErrInvalidSnippet},
		{Input{Snippets: new(make([]domain.Snippet, MaxSnippets+1))}, ErrInvalidSnippet},
		{Input{Skills: &[]domain.Skill{{Name: "My Skill", Description: "x"}}}, ErrInvalidSkill},
		{Input{Skills: &[]domain.Skill{{Name: "a", Description: "x"}, {Name: "a", Description: "y"}}}, ErrInvalidSkill},
		{Input{Skills: &[]domain.Skill{{Name: "browse", Description: "x"}}}, ErrInvalidSkill}, // shipped with Tide
		{Input{Skills: &[]domain.Skill{{Name: "a", Description: " "}}}, ErrInvalidSkill},
		{Input{Skills: &[]domain.Skill{{Name: "a", Description: string(make([]rune, 1025))}}}, ErrInvalidSkill},
		{Input{Skills: &[]domain.Skill{{Name: "a", Description: "x", Content: string(make([]byte, MaxSnippetSize+1))}}}, ErrInvalidSkill},
		{Input{Skills: new(make([]domain.Skill, MaxSkills+1))}, ErrInvalidSkill},
		{Input{SavedSearches: &[]domain.SavedSearch{{ID: "a", Name: " "}}}, ErrInvalidSavedSearch},
		{Input{SavedSearches: &[]domain.SavedSearch{{Name: "no id"}}}, ErrInvalidSavedSearch},
		{Input{SavedSearches: &[]domain.SavedSearch{{ID: "a", Name: "x", TagMode: "both"}}}, ErrInvalidSavedSearch},
		{Input{SavedSearches: &[]domain.SavedSearch{{ID: "a", Name: "x", NoFolderIDs: make([]string, MaxSavedSearchIDs+1)}}}, ErrInvalidSavedSearch},
		{Input{SavedSearches: &[]domain.SavedSearch{{ID: "a", Name: "x", TagIDs: []string{"t1"}, AnyTagIDs: []string{"t2"}}}}, ErrInvalidSavedSearch},
		{Input{SavedSearches: &[]domain.SavedSearch{{ID: "a", Name: "x", ParentID: "nope"}}}, ErrInvalidSavedSearch},
		{Input{SavedSearches: &[]domain.SavedSearch{{ID: "g", Name: "g"}, {ID: "a", Name: "x", ParentID: "g"}}}, ErrInvalidSavedSearch},                                          // not a group
		{Input{SavedSearches: &[]domain.SavedSearch{{ID: "g", Name: "g", Group: true, ParentID: "h"}, {ID: "h", Name: "h", Group: true, ParentID: "g"}}}, ErrInvalidSavedSearch}, // a cycle
		{Input{SavedSearches: &[]domain.SavedSearch{{ID: "a", Name: "x", NoTagIDs: make([]string, MaxSavedSearchIDs+1)}}}, ErrInvalidSavedSearch},
		{Input{SidebarSections: &[]domain.SidebarSection{{ID: "graph"}}}, ErrInvalidSidebar},
		{Input{SidebarSections: &[]domain.SidebarSection{{ID: "recent"}, {ID: "recent"}}}, ErrInvalidSidebar},
	}
	for _, test := range tests {
		process := Process(context.Background(), nil, test.input)
		process.Run()

		if !errors.Is(process.GetErr(), test.want) {
			t.Errorf("%+v: err = %v, want %v", test.input, process.GetErr(), test.want)
		}
	}
}

func TestEditUser(t *testing.T) {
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

	locale, view, sort, never, plan, keep, off, on := "en", "grid", "pinned,-updated", 0, "pro", "keep", false, true
	process := Process(ctx, tx, Input{Locale: &locale})
	process.Run()
	if process.HasErr() {
		t.Fatalf("edit: %v", process.GetErr())
	}
	if got := process.GetResult(); got.Locale != "en" || got.ID == "" || got.Theme != "notes" || got.ColorMode != "system" || got.TrashRetentionDays != 30 || got.NeighborsLimit != 50 || got.Plan != "base" || got.AfterMerge != "ask" || got.Sort != "" || !got.NotePreviews || !got.GraphLinks || !got.GraphNoteLinks || !got.GraphTagLinks || !got.GraphTags {
		t.Errorf("result = %+v, want locale en with ID and the default settings", got)
	}

	process = Process(ctx, tx, Input{View: &view, Sort: &sort, TrashRetentionDays: &never, NeighborsLimit: &never, Plan: &plan, AfterMerge: &keep, NotePreviews: &off, GraphLinks: &off, GraphNoteLinks: &off, GraphTagLinks: &on, GraphTags: &off})
	process.Run()
	if process.HasErr() {
		t.Fatalf("edit: %v", process.GetErr())
	}
	if got := process.GetResult(); got.Locale != "en" || got.View != "grid" || got.Sort != "pinned,-updated" || got.TrashRetentionDays != 0 || got.NeighborsLimit != 0 || got.Plan != "pro" || got.AfterMerge != "keep" || got.NotePreviews || got.GraphLinks || got.GraphNoteLinks || !got.GraphTagLinks || got.GraphTags {
		t.Errorf("result = %+v, want locale kept, view grid, sort pinned,-updated, retention 0, every neighbor, plan pro, forks kept, no previews", got)
	}

	if got := process.GetResult(); len(got.Snippets) != 0 {
		t.Errorf("snippets = %+v, want none by default", got.Snippets)
	}
	snippets := []domain.Snippet{{Name: "Meeting", Content: "## Meeting #work"}, {Name: "Day", Content: "# Today"}}
	process = Process(ctx, tx, Input{Snippets: &snippets})
	process.Run()
	if got := process.GetResult(); process.HasErr() || len(got.Snippets) != 2 || got.Snippets[1].Content != snippets[1].Content || got.Snippets[1].CreatedAt.IsZero() {
		t.Errorf("snippets: result = %+v, err = %v; want both saved and dated", got.Snippets, process.GetErr())
	}
	created := process.GetResult().Snippets[0].CreatedAt
	snippets[0].Content = "## Meeting #work #notes"
	process = Process(ctx, tx, Input{Snippets: &snippets})
	process.Run()
	if got := process.GetResult().Snippets[0]; process.HasErr() || !got.CreatedAt.Equal(created) || got.UpdatedAt.IsZero() {
		t.Errorf("snippet edited: %+v, err = %v; want its created_at %v kept", got, process.GetErr(), created)
	}

	searches := []domain.SavedSearch{{ID: "s1", Name: "Work", TagMode: "all"}, {ID: "s2", Name: "Recent", ParentID: "g1"}, {ID: "g1", Name: "Group", Group: true}}
	process = Process(ctx, tx, Input{SavedSearches: &searches})
	process.Run()
	if got := process.GetResult(); process.HasErr() || len(got.SavedSearches) != 3 || got.SavedSearches[0].Name != "Work" || got.SavedSearches[0].TagMode != "all" {
		t.Errorf("saved searches: result = %+v, err = %v; want both saved", got.SavedSearches, process.GetErr())
	}

	sections := []domain.SidebarSection{{ID: "folders", Shown: false}, {ID: "recent", Shown: true}}
	process = Process(ctx, tx, Input{SidebarSections: &sections})
	process.Run()
	if got := process.GetResult(); process.HasErr() || !slices.Equal(got.SidebarSections, sections) {
		t.Errorf("sidebar: result = %+v, err = %v; want %+v", got.SidebarSections, process.GetErr(), sections)
	}

	process = Process(ctx, tx, Input{})
	process.Run()
	if got := process.GetResult(); process.HasErr() || got.View != "grid" || len(got.Snippets) != 2 {
		t.Errorf("empty edit: result = %+v, err = %v; want the account unchanged", got, process.GetErr())
	}

	// A column the model does not know, like one left by an old version, is not read back.
	if _, err := tx.ExecContext(ctx, "ALTER TABLE users ADD COLUMN legacy boolean NOT NULL DEFAULT false"); err != nil {
		t.Fatal(err)
	}
	process = Process(ctx, tx, Input{View: &view})
	process.Run()
	if process.HasErr() {
		t.Errorf("edit with an unknown column: %v", process.GetErr())
	}

	// The name of another account is taken, whatever its case; the savepoint keeps tx usable.
	var other domain.User
	if err := tx.NewSelect().Model(&other).Where("id <> ?", domain.UserID(ctx)).Limit(1).Scan(ctx); err != nil {
		other = domain.User{Name: "edituser-other", PasswordHash: "-"}
		if _, err := tx.NewInsert().Model(&other).Exec(ctx); err != nil {
			t.Fatal(err)
		}
	}
	taken := " " + other.Name + " "
	process = Process(ctx, tx, Input{Name: &taken})
	process.Run()
	if !errors.Is(process.GetErr(), adduser.ErrNameTaken) {
		t.Errorf("taken name: err = %v, want ErrNameTaken", process.GetErr())
	}
	name := " renamed-" + other.Name + " "
	process = Process(ctx, tx, Input{Name: &name})
	process.Run()
	if got := process.GetResult(); process.HasErr() || got.Name != "renamed-"+other.Name {
		t.Errorf("rename: result = %+v, err = %v; want the name trimmed", got, process.GetErr())
	}

	// An avatar is an image of the account: not a stranger's id, not a non-uuid, not a PDF.
	for _, bad := range []string{"not-a-uuid", "00000000-0000-0000-0000-000000000000"} {
		process = Process(ctx, tx, Input{Avatar: &bad})
		process.Run()
		if !errors.Is(process.GetErr(), ErrInvalidAvatar) {
			t.Errorf("avatar %q: err = %v, want ErrInvalidAvatar", bad, process.GetErr())
		}
	}
	file := createfile.Process(ctx, tx, silo.NewMemory(), createfile.Input{Name: "me.png", Data: []byte("\x89PNG\r\n\x1a\n")})
	file.Run()
	if file.HasErr() {
		t.Fatal(file.GetErr())
	}
	pdf := createfile.Process(ctx, tx, silo.NewMemory(), createfile.Input{Name: "me.pdf", Data: []byte("%PDF-1.7")})
	pdf.Run()
	if pdf.HasErr() {
		t.Fatal(pdf.GetErr())
	}
	pdfID := pdf.GetResult().ID
	process = Process(ctx, tx, Input{Avatar: &pdfID})
	process.Run()
	if !errors.Is(process.GetErr(), ErrInvalidAvatar) {
		t.Errorf("pdf avatar: err = %v, want ErrInvalidAvatar", process.GetErr())
	}
	avatar, none := file.GetResult().ID, ""
	process = Process(ctx, tx, Input{Avatar: &avatar})
	process.Run()
	if got := process.GetResult(); process.HasErr() || got.Avatar != avatar {
		t.Errorf("avatar: result = %+v, err = %v; want %s", got, process.GetErr(), avatar)
	}
	process = Process(ctx, tx, Input{Avatar: &none})
	process.Run()
	if got := process.GetResult(); process.HasErr() || got.Avatar != "" {
		t.Errorf("no avatar: result = %+v, err = %v; want none", got, process.GetErr())
	}

	// The quick note folder is a folder of the account: not a note, not a stranger's id, not a non-uuid; "" is the root.
	folder := createfolder.Process(ctx, tx, createfolder.Input{Title: "Inbox"})
	folder.Run()
	note := createnote.Process(ctx, tx, createnote.Input{Content: "a note"})
	note.Run()
	if folder.HasErr() || note.HasErr() {
		t.Fatal(folder.GetErr(), note.GetErr())
	}
	for _, bad := range []string{"not-a-uuid", "00000000-0000-0000-0000-000000000000", note.GetResult().ID} {
		process = Process(ctx, tx, Input{QuickNoteFolder: &bad})
		process.Run()
		if !errors.Is(process.GetErr(), ErrInvalidQuickFolder) {
			t.Errorf("quick note folder %q: err = %v, want ErrInvalidQuickFolder", bad, process.GetErr())
		}
	}
	inbox := folder.GetResult().ID
	process = Process(ctx, tx, Input{QuickNoteFolder: &inbox})
	process.Run()
	if got := process.GetResult(); process.HasErr() || got.QuickNoteFolder != inbox {
		t.Errorf("quick note folder: result = %+v, err = %v; want %s", got, process.GetErr(), inbox)
	}
	process = Process(ctx, tx, Input{QuickNoteFolder: &none})
	process.Run()
	if got := process.GetResult(); process.HasErr() || got.QuickNoteFolder != "" {
		t.Errorf("root quick note folder: result = %+v, err = %v; want the root", got, process.GetErr())
	}

	// The draft is kept sealed and read back in clear, alone it keeps the settings' version, "" empties it.
	version := process.GetResult().UpdatedAt
	draft := "# Idea\n\nto write"
	process = Process(ctx, tx, Input{QuickNoteDraft: &draft, UpdatedAt: &version})
	process.Run()
	if got := process.GetResult(); process.HasErr() || string(got.QuickNoteDraft) != draft || !got.UpdatedAt.Equal(version) {
		t.Errorf("draft: result = %+v, err = %v; want %q and the version kept", got, process.GetErr(), draft)
	}
	var stored string
	if err := tx.NewSelect().Table("users").Column("quick_note_draft").Where("id = ?", domain.UserID(ctx)).Scan(ctx, &stored); err != nil || strings.Contains(stored, "Idea") {
		t.Errorf("stored draft = %q, err = %v; want it sealed", stored, err)
	}
	process = Process(ctx, tx, Input{QuickNoteDraft: &none})
	process.Run()
	if got := process.GetResult(); process.HasErr() || got.QuickNoteDraft != "" {
		t.Errorf("empty draft: result = %+v, err = %v; want none", got, process.GetErr())
	}
}

func TestEditUserGuards(t *testing.T) {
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

	searches := []domain.SavedSearch{{ID: "s1", Name: "Work"}}
	process := Process(ctx, tx, Input{SavedSearches: &searches})
	process.Run()
	if !errors.Is(process.GetErr(), ErrNoSavedSearches) {
		t.Errorf("saved searches on base: err = %v, want ErrNoSavedSearches", process.GetErr())
	}

	pro := "pro"
	process = Process(ctx, tx, Input{Plan: &pro, SavedSearches: &searches})
	process.Run()
	if process.HasErr() {
		t.Fatalf("saved searches with pro: %v", process.GetErr())
	}
	read := process.GetResult().UpdatedAt

	snippets := []domain.Snippet{{Name: "A"}}
	process = Process(ctx, tx, Input{Snippets: &snippets, UpdatedAt: &read})
	process.Run()
	if process.HasErr() || process.GetResult().UpdatedAt.Equal(read) {
		t.Fatalf("write over the version read: err = %v, updated_at = %v; want saved and bumped", process.GetErr(), process.GetResult().UpdatedAt)
	}

	other := []domain.Snippet{{Name: "B"}}
	process = Process(ctx, tx, Input{Snippets: &other, UpdatedAt: &read})
	process.Run()
	if !errors.Is(process.GetErr(), ErrStale) {
		t.Errorf("write over an older version: err = %v, want ErrStale", process.GetErr())
	}
	var user domain.User
	if err := tx.NewSelect().Model(&user).Where("id = ?", domain.UserID(ctx)).Scan(ctx); err != nil {
		t.Fatal(err)
	}
	if len(user.Snippets) != 1 || user.Snippets[0].Name != "A" {
		t.Errorf("snippets = %+v, want the first write kept", user.Snippets)
	}
}

// TestEditUserSkills: only ultra saves skills, dated by the server and sealed; a plan without them hides them, kept.
func TestEditUserSkills(t *testing.T) {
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

	skills := []domain.Skill{{Name: "my-recipes", Description: "Format my recipes", Content: "# Recipes"}}
	for _, plan := range []string{"base", "pro"} {
		process := Process(ctx, tx, Input{Plan: &plan, Skills: &skills})
		process.Run()
		if !errors.Is(process.GetErr(), ErrNoSkills) {
			t.Errorf("skills on %s: err = %v, want ErrNoSkills", plan, process.GetErr())
		}
	}

	ultra := "ultra"
	process := Process(ctx, tx, Input{Plan: &ultra, Skills: &skills})
	process.Run()
	got := process.GetResult().Skills
	if process.HasErr() || len(got) != 1 || got[0].Content != "# Recipes" || got[0].CreatedAt.IsZero() || got[0].UpdatedAt.IsZero() {
		t.Fatalf("skills on ultra: result = %+v, err = %v; want saved and dated", got, process.GetErr())
	}

	var sealed string
	if err := tx.NewSelect().Model((*domain.User)(nil)).ColumnExpr("skills #>> '{}'").Where("id = ?", domain.UserID(ctx)).Scan(ctx, &sealed); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sealed, "Recipes") {
		t.Errorf("skills stored in clear: %s", sealed)
	}

	none := []domain.Skill{}
	process = Process(ctx, tx, Input{Skills: &none})
	process.Run()
	if got := process.GetResult().Skills; process.HasErr() || len(got) != 0 {
		t.Errorf("no skills: result = %+v, err = %v; want none", got, process.GetErr())
	}
	process = Process(ctx, tx, Input{Skills: &skills})
	process.Run()

	base := "base"
	process = Process(ctx, tx, Input{Plan: &base})
	process.Run()
	if got := process.GetResult().Skills; process.HasErr() || len(got) != 0 {
		t.Errorf("skills on base: result = %+v, err = %v; want hidden", got, process.GetErr())
	}
	process = Process(ctx, tx, Input{Plan: &ultra})
	process.Run()
	if got := process.GetResult().Skills; process.HasErr() || len(got) != 1 {
		t.Errorf("skills back on ultra: result = %+v, err = %v; want the kept one", got, process.GetErr())
	}
}

func TestStampSkills(t *testing.T) {
	old := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	now := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	saved := []domain.Skill{
		{Name: "same", Description: "d", Content: "a", CreatedAt: old, UpdatedAt: old},
		{Name: "described", Description: "d", Content: "a", CreatedAt: old, UpdatedAt: old},
	}
	next := []domain.Skill{
		{Name: "same", Description: "d", Content: "a"},
		{Name: "described", Description: "e", Content: "a"},
		{Name: "new", Description: "d", Content: "c"},
	}
	want := domain.Skills{
		{Name: "same", Description: "d", Content: "a", CreatedAt: old, UpdatedAt: old},
		{Name: "described", Description: "e", Content: "a", CreatedAt: old, UpdatedAt: now},
		{Name: "new", Description: "d", Content: "c", CreatedAt: now, UpdatedAt: now},
	}
	if got := stampSkills(saved, next, now); !slices.Equal(got, want) {
		t.Errorf("stampSkills = %+v, want %+v", got, want)
	}
}

func TestStampSnippets(t *testing.T) {
	old := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	now := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	saved := []domain.Snippet{
		{Name: "same", Content: "a", CreatedAt: old, UpdatedAt: old},
		{Name: "edited", Content: "a", CreatedAt: old, UpdatedAt: old},
		{Name: "legacy", Content: "a"},
	}
	next := []domain.Snippet{
		{Name: "same", Content: "a"},
		{Name: "edited", Content: "b"},
		{Name: "legacy", Content: "a"},
		{Name: "new", Content: "c"},
		{Name: "renamed", Content: "d", CreatedAt: old},
	}
	want := domain.Snippets{
		{Name: "same", Content: "a", CreatedAt: old, UpdatedAt: old},
		{Name: "edited", Content: "b", CreatedAt: old, UpdatedAt: now},
		{Name: "legacy", Content: "a"},
		{Name: "new", Content: "c", CreatedAt: now, UpdatedAt: now},
		{Name: "renamed", Content: "d", CreatedAt: old, UpdatedAt: now},
	}
	if got := stampSnippets(saved, next, now); !slices.Equal(got, want) {
		t.Errorf("stampSnippets = %+v, want %+v", got, want)
	}
}
