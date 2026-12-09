package cmdrestore

import (
	"fmt"
	"github.com/cyril-fl/tide/v2/core/services/screen"

	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/spf13/cobra"
)

// Restore takes items out of the trash, by uuid, with everything removed at the same time, through POST /api/restore.
func Restore(cobra *cobra.Command, args []string) error {
	asJSON, err := cobra.Flags().GetBool("json")
	if err != nil {
		return err
	}
	client, err := apiclient.Read().Client()
	if err != nil {
		return err
	}
	response, err := apiclient.Decode[[]apiclient.DomainItem](client.PostApiRestore(cobra.Context(), apiclient.RestoreBody{Ids: args}))
	if err != nil {
		return err
	}

	if asJSON {
		screen.PrintJSON(response)
		return nil
	}
	fmt.Printf("Successfully restored %d item(s)\n", len(response))
	return nil
}
