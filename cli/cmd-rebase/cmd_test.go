package cmdrebase

import (
	"strings"
	"testing"

	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient/apitest"
	"github.com/cyril-fl/tide/v2/config"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/process/createnote"
	"github.com/cyril-fl/tide/v2/core/services/process/forknote"
	"github.com/cyril-fl/tide/v2/core/services/process/patchnote"
	"github.com/cyril-fl/tide/v2/core/services/process/readitem"
	"github.com/spf13/cobra"
)

const base = "a\n\nb\n\nc"

// The original's change comes into the fork; a clash is listed and writes nothing; --content is saved as is; a
// locked fork is refused.
func TestRebase(t *testing.T) {
	ctx, tx := apitest.Serve(t)
	run := func(args ...string) (string, error) {
		command := &cobra.Command{}
		plumcliutilsargs.Makeflags(command, config.Current.Commands.CLI.Rebase.Flags)
		command.SetContext(ctx)
		if err := command.ParseFlags(args); err != nil {
			t.Fatal(err)
		}
		return apitest.Stdout(t, func() error { return Rebase(command, command.Flags().Args()) })
	}
	pair := func(forkText, originText string) string {
		seed := createnote.Process(ctx, tx, createnote.Input{Content: base})
		seed.Run()
		made := forknote.Process(ctx, tx, forknote.Input{ID: seed.GetResult().ID, Content: base})
		made.Run()
		for id, text := range map[string]string{made.GetResult().ID: forkText, seed.GetResult().ID: originText} {
			patch := patchnote.Process(ctx, tx, patchnote.Input{ID: id, Content: &text})
			patch.Run()
			if patch.HasErr() {
				t.Fatal(patch.GetErr())
			}
		}
		return made.GetResult().ID
	}
	text := func(id string) string {
		note := readitem.Process(ctx, tx, domain.NOTE, id)
		note.Run()
		return note.GetResult().Content
	}

	fork := pair("A\n\nb\n\nc", "a\n\nb\n\nC")
	if printed, err := run(fork); err != nil || !strings.HasPrefix(printed, "Successfully rebased") || text(fork) != "A\n\nb\n\nC" {
		t.Errorf("printed %q, err = %v, text %q; want both changes in the fork", printed, err, text(fork))
	}

	fork = pair("a\n\nF\n\nc", "a\n\nO\n\nc")
	printed, err := run(fork)
	if err == nil || !strings.Contains(printed, "fork:\n    F") || !strings.Contains(printed, "original:\n    O") || text(fork) != "a\n\nF\n\nc" {
		t.Errorf("conflict: printed %q, err = %v; want both sides listed, the fork untouched", printed, err)
	}
	if _, err = run(fork, "--content", "a\n\nboth\n\nc"); err != nil || text(fork) != "a\n\nboth\n\nc" {
		t.Errorf("--content: err = %v, text %q; want the text as given", err, text(fork))
	}

	fork = pair("A\n\nb\n\nc", "a\n\nb\n\nC")
	locked := true
	lock := patchnote.Process(ctx, tx, patchnote.Input{ID: fork, Readonly: &locked})
	lock.Run()
	if lock.HasErr() {
		t.Fatal(lock.GetErr())
	}
	if _, err = run(fork); err == nil || !strings.HasPrefix(err.Error(), "cannot rebase: ") {
		t.Errorf("locked fork: err = %v; want cannot rebase", err)
	}
}
