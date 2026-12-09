package cmddeletefolder

import (
	"fmt"
	"github.com/cyril-fl/tide/v2/core/services/screen"

	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/spf13/cobra"
)

// Delete moves folders and their whole content to the trash, by uuid, in one DELETE /api/folders; an unknown
// one is skipped.
func Delete(cobra *cobra.Command, args []string) error {
	asJSON, err := cobra.Flags().GetBool("json")
	if err != nil {
		return err
	}
	client, err := apiclient.Read().Client()
	if err != nil {
		return err
	}
	response, err := apiclient.Decode[[]apiclient.DomainItem](client.DeleteApiFolders(cobra.Context(), apiclient.DeleteitemsBody{Ids: args}))
	if err != nil {
		return err
	}

	if asJSON {
		screen.PrintJSON(response)
		return nil
	}
	fmt.Printf("Successfully deleted %d item(s): folders and their content\n", len(response))
	return nil
}
