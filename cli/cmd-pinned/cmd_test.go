package cmdpinned

import (
	"encoding/json"
	"testing"

	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient/apitest"
	"github.com/cyril-fl/tide/v2/config"
	"github.com/cyril-fl/tide/v2/core/domain"
	"github.com/cyril-fl/tide/v2/core/services/navigator"
	"github.com/cyril-fl/tide/v2/core/services/process/createfolder"
	"github.com/cyril-fl/tide/v2/core/services/process/createnote"
	"github.com/cyril-fl/tide/v2/core/services/process/listpinned"
	"github.com/cyril-fl/tide/v2/core/services/process/pinnote"
	"github.com/spf13/cobra"
)

// The pinned notes and folders come through the API, as JSON and as the navigator's page; a folder row shows its
// content.
func TestPinned(t *testing.T) {
	ctx, tx := apitest.Serve(t)
	folder := createfolder.Process(ctx, tx, createfolder.Input{Title: "Box"})
	folder.Run()
	if folder.HasErr() {
		t.Fatal(folder.GetErr())
	}
	boxID := folder.GetResult().ID
	for _, input := range []createnote.Input{{Content: "# Inside", ParentID: boxID}, {Content: "# Loose"}} {
		note := createnote.Process(ctx, tx, input)
		if note.Run(); note.HasErr() {
			t.Fatal(note.GetErr())
		}
	}
	pin := pinnote.Process(ctx, tx, domain.FOLDER, boxID, true)
	if pin.Run(); pin.HasErr() {
		t.Fatal(pin.GetErr())
	}

	command := &cobra.Command{}
	plumcliutilsargs.Makeflags(command, config.Current.Commands.CLI.Pinned.Flags)
	command.SetContext(ctx)
	if err := command.Flags().Set("json", "true"); err != nil {
		t.Fatal(err)
	}
	printed, err := apitest.Stdout(t, func() error { return Pinned(command, nil) })
	var pinned []listpinned.Pinned
	if err != nil || json.Unmarshal([]byte(printed), &pinned) != nil || len(pinned) != 1 || pinned[0].ID != boxID {
		t.Errorf("printed %q, err = %v; want Box as JSON", printed, err)
	}

	client, err := apiclient.Read().Client()
	if err != nil {
		t.Fatal(err)
	}
	page, err := loadPage(ctx, client, navigator.Target{})
	if err != nil || len(page.Rows) != 1 || page.Rows[0].Target != (navigator.Target{Kind: kindFolder, Key: boxID}) {
		t.Fatalf("page = %+v, err = %v; want Box as a folder row", page, err)
	}
	page, err = loadPage(ctx, client, page.Rows[0].Target)
	if err != nil || len(page.Rows) != 1 || page.Rows[0].Cells[0] != "Inside" || page.Rows[0].Target.Kind != navigator.KindNote {
		t.Errorf("folder page = %+v, err = %v; want the note Inside", page, err)
	}
}
