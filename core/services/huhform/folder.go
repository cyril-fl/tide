package huhform

import (
	"context"

	"charm.land/huh/v2"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
)

// PickParent reads the account's folders and asks for one, the root first: the --parent-from-list of the commands.
func PickParent(ctx context.Context, client *apiclient.ClientWithResponses) (string, error) {
	folders, err := apiclient.Folders(ctx, client)
	if err != nil {
		return "", err
	}
	return PickFolder(folders)
}

// PickFolder asks for a folder in a list of paths ("/" filters it) and returns its id ("" = the root).
func PickFolder(folders []apiclient.ListfoldersFolder) (string, error) {
	id := ""
	picker := huh.NewSelect[string]().Title("Folder").Options(folderOptions(folders)...).Value(&id)
	return id, New(picker).Run()
}

// folderOptions shows paths, the root first; the value is the folder id.
func folderOptions(folders []apiclient.ListfoldersFolder) []huh.Option[string] {
	options := []huh.Option[string]{huh.NewOption("/", "")}
	for _, folder := range folders {
		options = append(options, huh.NewOption(folder.Path, folder.Id))
	}
	return options
}
