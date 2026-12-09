package cmdmerge

import (
	"encoding/json"
	"strings"
	"testing"

	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient/apitest"
	"github.com/cyril-fl/tide/v2/config"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/huhform"
	"github.com/cyril-fl/tide/v2/core/services/process/createnote"
	"github.com/cyril-fl/tide/v2/core/services/process/forknote"
	"github.com/cyril-fl/tide/v2/core/services/process/patchnote"
	"github.com/cyril-fl/tide/v2/core/services/process/readitem"
	"github.com/spf13/cobra"
)

const base = "a\n\nb\n\nc"

// A fork changing a and an original changing c merge into both; a clash on b is listed and writes nothing; --content
// is saved as is; the fork is trashed or kept as the flag, then the account's after_merge, say; a locked original is refused.
func TestMerge(t *testing.T) {
	ctx, tx := apitest.Serve(t)
	run := func(args ...string) (string, error) {
		command := &cobra.Command{}
		plumcliutilsargs.Makeflags(command, config.Current.Commands.CLI.Merge.Flags)
		command.SetContext(ctx)
		if err := command.ParseFlags(args); err != nil {
			t.Fatal(err)
		}
		return apitest.Stdout(t, func() error { return Merge(command, command.Flags().Args()) })
	}
	// pair is an original and its fork, both made from base then given their own text.
	pair := func(forkText, originText string) (fork, original string) {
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
		return made.GetResult().ID, seed.GetResult().ID
	}
	read := func(id string) readitem.Result {
		note := readitem.Process(ctx, tx, domain.NOTE, id)
		note.Run()
		return note.GetResult()
	}
	exists := func(id string) bool {
		note := readitem.Process(ctx, tx, domain.NOTE, id)
		note.Run()
		return !note.HasErr()
	}
	afterMerge := func(value string) {
		if _, err := apiclient.EditMe(ctx, mustClient(t), func(apiclient.DomainUser) (apiclient.EdituserInput, error) {
			return apiclient.EdituserInput{AfterMerge: &value}, nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	const merged = "A\n\nb\n\nC"

	fork, original := pair("A\n\nb\n\nc", "a\n\nb\n\nC")
	printed, err := run(fork, "--keep")
	if err != nil || !strings.HasPrefix(printed, "Successfully merged") || read(original).Content != merged || !exists(fork) {
		t.Errorf("printed %q, err = %v, text %q; want the merge saved and the fork kept", printed, err, read(original).Content)
	}

	fork, original = pair("A\n\nb\n\nc", "a\n\nb\n\nC")
	printed, err = run(fork, "--trash", "--json")
	var item apiclient.ReaditemResult
	if err == nil {
		err = json.Unmarshal([]byte(printed), &item)
	}
	if err != nil || item.Item.Id != original || exists(fork) {
		t.Errorf("--trash --json printed %q, err = %v; want the original, the fork in the trash", printed, err)
	}

	fork, original = pair("a\n\nF\n\nc", "a\n\nO\n\nc")
	printed, err = run(fork, "--keep")
	if err == nil || !strings.Contains(err.Error(), "conflict") || !strings.Contains(printed, "fork:\n    F") || !strings.Contains(printed, "original:\n    O") || read(original).Content != "a\n\nO\n\nc" {
		t.Errorf("conflict: printed %q, err = %v; want both sides listed, the original untouched", printed, err)
	}
	printed, err = run(fork, "--keep", "--json")
	if err == nil || !strings.Contains(printed, `"conflicts": 1`) {
		t.Errorf("conflict --json printed %q, err = %v; want the parts", printed, err)
	}
	printed, err = run(fork, "--keep", "--content", "a\n\nF and O\n\nc")
	if err != nil || read(original).Content != "a\n\nF and O\n\nc" {
		t.Errorf("--content printed %q, err = %v, text %q; want the text as given", printed, err, read(original).Content)
	}

	fork, original = pair("A\n\nb\n\nc", "a\n\nb\n\nC")
	afterMerge("ask")
	if _, err = run(fork); err != errAsk || read(original).Content == merged {
		t.Errorf("ask without a terminal: err = %v, text %q; want errAsk and nothing written", err, read(original).Content)
	}
	interactive = func() bool { return true }
	huhform.Input = strings.NewReader("y\r")
	t.Cleanup(func() { interactive, huhform.Input = func() bool { return false }, nil })
	if _, err = run(fork); err != nil || read(original).Content != merged {
		t.Errorf("ask in a terminal: err = %v, text %q; want the merge", err, read(original).Content)
	}
	if exists(fork) {
		t.Error("ask answered yes: the fork was not trashed")
	}
	interactive, huhform.Input = func() bool { return false }, nil

	for value, trashed := range map[string]bool{"delete": true, "keep": false} {
		afterMerge(value)
		fork, _ = pair("A\n\nb\n\nc", "a\n\nb\n\nC")
		if _, err = run(fork); err != nil {
			t.Fatal(err)
		}
		if exists(fork) == trashed {
			t.Errorf("after_merge %s: fork trashed = %v, want %v", value, !exists(fork), trashed)
		}
	}
	afterMerge("delete")
	fork, _ = pair("A\n\nb\n\nc", "a\n\nb\n\nC")
	if _, err = run(fork, "--keep"); err != nil || !exists(fork) {
		t.Errorf("--keep over after_merge delete: err = %v; want the fork kept", err)
	}

	fork, original = pair("A\n\nb\n\nc", "a\n\nb\n\nC")
	locked := true
	lock := patchnote.Process(ctx, tx, patchnote.Input{ID: original, Readonly: &locked})
	lock.Run()
	if lock.HasErr() {
		t.Fatal(lock.GetErr())
	}
	if _, err = run(fork, "--keep"); err == nil || !strings.HasPrefix(err.Error(), "cannot merge: ") {
		t.Errorf("locked original: err = %v; want cannot merge", err)
	}
}

func mustClient(t *testing.T) *apiclient.ClientWithResponses {
	client, err := apiclient.Read().Client()
	if err != nil {
		t.Fatal(err)
	}
	return client
}
