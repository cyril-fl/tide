package cmdunmerge

import (
	"encoding/json"
	"strings"
	"testing"

	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient/apitest"
	"github.com/cyril-fl/tide/v2/config"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/process/createnote"
	"github.com/cyril-fl/tide/v2/core/services/process/forknote"
	"github.com/cyril-fl/tide/v2/core/services/process/mergefork"
	"github.com/cyril-fl/tide/v2/core/services/process/readitem"
	"github.com/cyril-fl/tide/v2/core/services/process/unmergefork"
	"github.com/spf13/cobra"
)

// Without a merge the API refuses with its reason; after one the original is back as it was, printed or as JSON.
func TestUnmerge(t *testing.T) {
	ctx, tx := apitest.Serve(t)
	seed := createnote.Process(ctx, tx, createnote.Input{Content: "# Courses\n\n- Pain"})
	seed.Run()
	if seed.HasErr() {
		t.Fatal(seed.GetErr())
	}
	original := seed.GetResult().ID
	fork := forknote.Process(ctx, tx, forknote.Input{ID: original, Content: "# Copie\n\n- Pain"})
	fork.Run()
	if fork.HasErr() {
		t.Fatal(fork.GetErr())
	}
	forkID := fork.GetResult().ID

	unmerge := func(args ...string) (string, error) {
		command := &cobra.Command{}
		plumcliutilsargs.Makeflags(command, config.Current.Commands.CLI.Unmerge.Flags)
		command.SetContext(ctx)
		if err := command.ParseFlags(args); err != nil {
			t.Fatal(err)
		}
		return apitest.Stdout(t, func() error { return Unmerge(command, command.Flags().Args()) })
	}
	text := func() string {
		read := readitem.Process(ctx, tx, domain.NOTE, original)
		read.Run()
		return read.GetResult().Content
	}
	merge := func() {
		note := readitem.Process(ctx, tx, domain.NOTE, original)
		note.Run()
		at := note.GetResult().Item.UpdatedAt
		if at.IsZero() {
			at = note.GetResult().Item.CreatedAt
		}
		merged := mergefork.Process(ctx, tx, mergefork.Input{ID: forkID, Content: "# Courses\n\n- Pain\n- Lait", Base: "# Copie\n\n- Pain\n- Lait", UpdatedAt: &at})
		merged.Run()
		if merged.HasErr() {
			t.Fatal(merged.GetErr())
		}
	}

	if _, err := unmerge(forkID); err == nil || !strings.Contains(err.Error(), unmergefork.ErrNoMerge.Error()) {
		t.Errorf("no merge: err = %v, want %v", err, unmergefork.ErrNoMerge)
	}

	merge()
	printed, err := unmerge(forkID)
	if err != nil || !strings.HasPrefix(printed, "Successfully unmerged") || text() != "# Courses\n\n- Pain" {
		t.Errorf("printed %q, err = %v, text %q; want the original back", printed, err, text())
	}

	merge()
	printed, err = unmerge(forkID, "--json")
	var back apiclient.ReaditemResult
	if err == nil {
		err = json.Unmarshal([]byte(printed), &back)
	}
	if err != nil || back.Item.Id != original || apiclient.Deref(back.Content) != "# Courses\n\n- Pain" {
		t.Errorf("--json printed %q, err = %v; want the original as saved", printed, err)
	}
}
