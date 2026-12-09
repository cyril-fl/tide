package cmdfork

import (
	"encoding/json"
	"strings"
	"testing"

	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient/apitest"
	"github.com/cyril-fl/tide/v2/config"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/process/createnote"
	"github.com/cyril-fl/tide/v2/core/services/process/readfork"
	"github.com/spf13/cobra"
)

// The fork is made from the note's current text, remembers its original, and prints as the notes created do.
func TestFork(t *testing.T) {
	ctx, tx := apitest.Serve(t)
	seed := createnote.Process(ctx, tx, createnote.Input{Content: "# Courses\n\n- Pain"})
	seed.Run()
	if seed.HasErr() {
		t.Fatal(seed.GetErr())
	}
	original := seed.GetResult().ID

	fork := func(args ...string) (string, error) {
		command := &cobra.Command{}
		plumcliutilsargs.Makeflags(command, config.Current.Commands.CLI.Fork.Flags)
		command.SetContext(ctx)
		if err := command.ParseFlags(args); err != nil {
			t.Fatal(err)
		}
		return apitest.Stdout(t, func() error { return Fork(command, command.Flags().Args()) })
	}

	printed, err := fork(original)
	if err != nil || !strings.HasPrefix(printed, "Successfully created fork ") {
		t.Fatalf("printed %q, err = %v", printed, err)
	}
	printed, err = fork(original, "--json")
	var item domain.Item
	if err == nil {
		err = json.Unmarshal([]byte(printed), &item)
	}
	if err != nil || item.ID == "" || item.ID == original {
		t.Fatalf("--json printed %q, err = %v; want the fork", printed, err)
	}
	origin := readfork.Process(ctx, tx, item.ID)
	origin.Run()
	if origin.HasErr() || origin.GetResult().ForkOf != original || origin.GetResult().Base != "# Courses\n\n- Pain" {
		t.Errorf("origin = %+v, %v; want a fork of the note with its text as base", origin.GetResult(), origin.GetErr())
	}
	if _, err := fork("00000000-0000-0000-0000-000000000000"); err == nil {
		t.Error("forking a missing note succeeded")
	}
}
