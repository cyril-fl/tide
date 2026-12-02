package listtrash

import (
	"context"
	"testing"

	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/createnote"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
	"github.com/cyril-fl/tide/v2/core/services/process/deleteitems"
	"github.com/cyril-fl/tide/v2/core/services/testaccount"
)

// A page of the trash is a slice of the whole list, in its order, with the total of every removal.
func TestPage(t *testing.T) {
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

	for _, content := range []string{"# A", "# B", "# C"} {
		note := createnote.Process(ctx, tx, createnote.Input{Content: content})
		note.Run()
		if note.HasErr() {
			t.Fatal(note.GetErr())
		}
		trash := deleteitems.Process(ctx, tx, domain.NOTE, []string{note.GetResult().ID})
		if trash.Run(); trash.HasErr() {
			t.Fatal(trash.GetErr())
		}
	}
	all := Process(ctx, tx)
	if all.Run(); all.HasErr() || len(all.GetResult()) != 3 || all.GetTotal() != 3 {
		t.Fatalf("all = %+v, %d, %v; want 3", all.GetResult(), all.GetTotal(), all.GetErr())
	}
	for _, page := range []struct{ limit, offset, want int }{{1, 1, 1}, {0, 2, 1}, {5, 0, 3}, {2, 9, 0}} {
		got := Process(ctx, tx).Page(page.limit, page.offset)
		got.Run()
		if got.HasErr() || len(got.GetResult()) != page.want || got.GetTotal() != 3 {
			t.Errorf("Page(%d, %d) = %d of %d, %v; want %d of 3", page.limit, page.offset, len(got.GetResult()), got.GetTotal(), got.GetErr(), page.want)
			continue
		}
		if page.want > 0 && got.GetResult()[0].ID != all.GetResult()[page.offset].ID {
			t.Errorf("Page(%d, %d) starts at %s, want %s", page.limit, page.offset, got.GetResult()[0].ID, all.GetResult()[page.offset].ID)
		}
	}
}
