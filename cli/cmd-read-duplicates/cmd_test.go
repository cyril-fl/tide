package cmdreadduplicates

import (
	"encoding/json"
	"strings"
	"testing"

	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient/apitest"
	"github.com/cyril-fl/tide/v2/config"
	"github.com/cyril-fl/tide/v2/core/services/process/createfolder"
	"github.com/cyril-fl/tide/v2/core/services/process/createnote"
	"github.com/spf13/cobra"
)

// show duplicates groups the notes sharing a title anywhere, --same-path those sharing a path, as text or JSON.
func TestDuplicates(t *testing.T) {
	ctx, tx := apitest.Serve(t)
	folder := createfolder.Process(ctx, tx, createfolder.Input{Title: "Work"})
	folder.Run()
	if folder.HasErr() {
		t.Fatal(folder.GetErr())
	}
	for _, input := range []createnote.Input{{Content: "# Pizza\none"}, {Content: "# Pizza\ntwo"}, {Content: "# pizza\nthree", ParentID: folder.GetResult().ID}, {Content: "# Alone"}} {
		note := createnote.Process(ctx, tx, input)
		note.Run()
		if note.HasErr() {
			t.Fatal(note.GetErr())
		}
	}

	list := func(flags ...string) (string, error) {
		command := &cobra.Command{}
		plumcliutilsargs.Makeflags(command, config.Current.Commands.CLI.ReadDuplicates.Flags)
		command.SetContext(ctx)
		for i := 0; i < len(flags); i += 2 {
			if err := command.Flags().Set(flags[i], flags[i+1]); err != nil {
				t.Fatal(err)
			}
		}
		return apitest.Stdout(t, func() error { return Read(command, nil) })
	}

	printed, err := list("json", "true")
	var groups []apiclient.ListduplicatesGroup
	if err != nil || json.Unmarshal([]byte(printed), &groups) != nil || len(groups) != 1 || len(groups[0].Notes) != 3 {
		t.Errorf("--json = %q, err = %v; want one group of 3 Pizza", printed, err)
	}
	printed, err = list("same-path", "true")
	if err != nil || !strings.HasPrefix(printed, "/Pizza\n") || strings.Count(printed, " /Pizza ") != 2 || strings.Contains(printed, "Work") {
		t.Errorf("--same-path = %q, err = %v; want the 2 notes of /Pizza", printed, err)
	}
}
