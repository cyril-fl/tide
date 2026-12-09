package cmdpinned

import (
	"context"
	"fmt"

	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	cmdeditnote "github.com/cyril-fl/tide/v2/cli/cmd-edit-note"
	cmdreadfolder "github.com/cyril-fl/tide/v2/cli/cmd-read-folder"
	cmdreadnote "github.com/cyril-fl/tide/v2/cli/cmd-read-note"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/cyril-fl/tide/v2/core/services/navigator"
	"github.com/cyril-fl/tide/v2/core/services/screen"
	"github.com/spf13/cobra"
)

// kindFolder marks a folder row: ↳ shows its content.
const kindFolder = "folder"

// Pinned lists the pinned notes and folders, through GET /api/pinned; ↳ opens a note or shows a folder, ^E edits a
// note, --json prints them for scripts.
func Pinned(cobra *cobra.Command, args []string) error {
	ctx := cobra.Context()
	var asJSON bool
	if err := plumcliutilsargs.GetBoolFlags(cobra, map[string]*bool{"json": &asJSON}); err != nil {
		return err
	}
	client, err := apiclient.Read().Client()
	if err != nil {
		return err
	}
	if asJSON {
		pinned, err := apiclient.Decode[[]apiclient.ListpinnedPinned](client.GetApiPinned(ctx))
		if err == nil {
			screen.PrintJSON(pinned)
		}
		return err
	}
	load := func(target navigator.Target) (navigator.Page, error) { return loadPage(ctx, client, target) }
	return navigator.Run(load, navigator.Target{}, navigator.Options{EnterOpens: true}, func(action navigator.Action, note navigator.Target) error {
		if action == navigator.ActionEdit {
			return cmdeditnote.Interactive(ctx, note.Key)
		}
		return cmdreadnote.View(ctx, note.Key)
	})
}

func loadPage(ctx context.Context, client *apiclient.ClientWithResponses, target navigator.Target) (navigator.Page, error) {
	if target.Kind == kindFolder {
		return folderPage(ctx, client, target.Key)
	}
	pinned, err := apiclient.Decode[[]apiclient.ListpinnedPinned](client.GetApiPinned(ctx))
	if err != nil {
		return navigator.Page{}, err
	}
	page := navigator.Page{Title: "Pinned", Info: count(len(pinned), "item"), Empty: "Nothing pinned"}
	for _, item := range pinned {
		page.Rows = append(page.Rows, row(item.Id, item.Kind, item.Title, item.Path))
	}
	return page, nil
}

// folderPage is a pinned folder's content, its subfolders browsable in turn.
func folderPage(ctx context.Context, client *apiclient.ClientWithResponses, id string) (navigator.Page, error) {
	folder, err := cmdreadfolder.Fetch(ctx, client, id)
	if err != nil {
		return navigator.Page{}, err
	}
	page := navigator.Page{Title: folder.Item.Title, Path: folder.Path, Empty: cmdreadfolder.EmptyFolder}
	if folder.Children != nil {
		for _, child := range *folder.Children {
			page.Rows = append(page.Rows, row(child.Id, child.Kind, child.Title, ""))
		}
		page.Info = count(len(*folder.Children), "item")
	}
	return page, nil
}

func row(id string, kind apiclient.DomainKind, title, path string) navigator.Row {
	if title == "" {
		title = "untitled"
	}
	target := navigator.Target{Kind: navigator.KindNote, Key: id}
	if kind == apiclient.FOLDER {
		title, target.Kind = title+"/", kindFolder
	}
	return navigator.Row{Cells: []string{title, path}, Target: target}
}

func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
