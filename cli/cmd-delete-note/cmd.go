package cmddeletenote

import (
	"fmt"
	"github.com/cyril-fl/tide/v2/core/services/screen"

	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/spf13/cobra"
)

// Delete moves notes to the trash, by uuid, in one DELETE /api/notes; an unknown one is skipped.
func Delete(cobra *cobra.Command, args []string) error {
	asJSON, err := cobra.Flags().GetBool("json")
	if err != nil {
		return err
	}
	client, err := apiclient.Read().Client()
	if err != nil {
		return err
	}
	response, err := client.DeleteApiNotesWithResponse(cobra.Context(), apiclient.DeleteitemsBody{Ids: args})
	if err != nil {
		return err
	}
	if response.JSON200 == nil {
		return apiclient.Fail(response.HTTPResponse, response.Body)
	}

	if asJSON {
		screen.PrintJSON(*response.JSON200)
		return nil
	}
	fmt.Printf("Successfully deleted %d note(s)\n", len(*response.JSON200))
	return nil
}
