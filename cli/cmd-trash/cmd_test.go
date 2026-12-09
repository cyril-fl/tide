package cmdtrash

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient/apitest"
	"github.com/cyril-fl/tide/v2/config"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/process/createnote"
	"github.com/cyril-fl/tide/v2/core/services/process/deleteitems"
	"github.com/cyril-fl/tide/v2/core/services/process/listtrash"
	"github.com/spf13/cobra"
)

func TestPurge(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	tests := map[string]struct {
		deletedAt time.Time
		retention int
		want      string
	}{
		"today":        {now, 30, "purged in 30 days"},
		"last day":     {now.AddDate(0, 0, -29), 30, "purged in 1 day"},
		"overdue":      {now.AddDate(0, 0, -31), 30, "purged at next start"},
		"never":        {now.AddDate(0, 0, -400), 0, "kept"},
		"some hours":   {now.Add(-5 * time.Hour), 2, "purged in 2 days"},
		"server ahead": {now.Add(3 * time.Millisecond), 30, "purged in 30 days"}, // its clock a little ahead of the CLI's
	}

	for name, test := range tests {
		if got := purge(test.deletedAt, test.retention, now); got != test.want {
			t.Errorf("%s: purge() = %q, want %q", name, got, test.want)
		}
	}
}

// The trash and the account's retention come through the API; --json keeps the fields of listtrash.
func TestTrash(t *testing.T) {
	ctx, tx := apitest.Serve(t)
	note := createnote.Process(ctx, tx, createnote.Input{Content: "# Gone"})
	note.Run()
	if note.HasErr() {
		t.Fatal(note.GetErr())
	}
	removed := deleteitems.Process(ctx, tx, domain.NOTE, []string{note.GetResult().ID})
	removed.Run()
	if removed.HasErr() {
		t.Fatal(removed.GetErr())
	}

	command := &cobra.Command{}
	plumcliutilsargs.Makeflags(command, config.Current.Commands.CLI.Trash.Flags)
	command.SetContext(ctx)
	printed, err := apitest.Stdout(t, func() error { return Trash(command, nil) })
	if err != nil || !strings.Contains(printed, "Gone") || !strings.Contains(printed, "purged in 30 days") {
		t.Errorf("printed %q, err = %v; want the note and its purge", printed, err)
	}

	if err := command.Flags().Set("limit", "1"); err != nil {
		t.Fatal(err)
	}
	if err := command.Flags().Set("json", "true"); err != nil {
		t.Fatal(err)
	}
	printed, err = apitest.Stdout(t, func() error { return Trash(command, nil) })
	var trash []listtrash.Trashed
	if err != nil || json.Unmarshal([]byte(printed), &trash) != nil || len(trash) != 1 || trash[0].ID != note.GetResult().ID {
		t.Errorf("printed %q, err = %v; want the note as JSON", printed, err)
	}
}

// The header says how many removals the page shows of how many, and the retention.
func TestInfo(t *testing.T) {
	for _, test := range []struct {
		removals, total, retention int
		want                       string
	}{
		{1, 1, 30, "1 removal · purged after 30 days"},
		{2, 2, 0, "2 removals · never purged"},
		{1, 3, 30, "1 of 3 removals (--limit, --offset) · purged after 30 days"},
	} {
		if got := info(test.removals, test.total, test.retention); got != test.want {
			t.Errorf("info(%d, %d, %d) = %q, want %q", test.removals, test.total, test.retention, got, test.want)
		}
	}
}

// One removal, then the whole trash, go for good; an unknown uuid is the API's 404; a "no" at the question deletes nothing.
func TestEmpty(t *testing.T) {
	ctx, tx := apitest.Serve(t)
	trashed := func(title string) string {
		note := createnote.Process(ctx, tx, createnote.Input{Content: "# " + title})
		note.Run()
		if note.HasErr() {
			t.Fatal(note.GetErr())
		}
		removed := deleteitems.Process(ctx, tx, domain.NOTE, []string{note.GetResult().ID})
		removed.Run()
		if removed.HasErr() {
			t.Fatal(removed.GetErr())
		}
		return note.GetResult().ID
	}
	left := func() int {
		list := listtrash.Process(ctx, tx)
		list.Run()
		if list.HasErr() {
			t.Fatal(list.GetErr())
		}
		return len(list.GetResult())
	}
	empty := func(args ...string) (string, error) {
		command := &cobra.Command{}
		plumcliutilsargs.Makeflags(command, config.Current.Commands.CLI.TrashEmpty.Flags)
		if err := command.Flags().Set("yes", "true"); err != nil {
			t.Fatal(err)
		}
		command.SetContext(ctx)
		return apitest.Stdout(t, func() error { return Empty(command, args) })
	}

	first, _ := trashed("First"), trashed("Second")
	if _, err := empty("00000000-0000-0000-0000-000000000000"); err == nil || left() != 2 {
		t.Errorf("unknown uuid: err = %v, %d removals left; want an error and 2", err, left())
	}
	if printed, err := empty(first); err != nil || !strings.Contains(printed, "Successfully deleted "+first) || left() != 1 {
		t.Errorf("one removal: printed %q, err = %v, %d left; want 1", printed, err, left())
	}
	if printed, err := empty(); err != nil || !strings.Contains(printed, "Successfully emptied the trash") || left() != 0 {
		t.Errorf("all: printed %q, err = %v, %d left; want 0", printed, err, left())
	}
}

// ↳ on a row of the screen takes the removal out of the trash.
func TestRestore(t *testing.T) {
	ctx, tx := apitest.Serve(t)
	note := createnote.Process(ctx, tx, createnote.Input{Content: "# Back"})
	note.Run()
	if note.HasErr() {
		t.Fatal(note.GetErr())
	}
	id := note.GetResult().ID
	removed := deleteitems.Process(ctx, tx, domain.NOTE, []string{id})
	if removed.Run(); removed.HasErr() {
		t.Fatal(removed.GetErr())
	}

	client, err := apiclient.Read().Client()
	if err != nil {
		t.Fatal(err)
	}
	if err := restore(ctx, client, id); err != nil {
		t.Fatal(err)
	}
	left := listtrash.Process(ctx, tx)
	if left.Run(); left.HasErr() || len(left.GetResult()) != 0 {
		t.Errorf("trash = %+v, err = %v; want empty after restore", left.GetResult(), left.GetErr())
	}
}
