package cmddeletesearch

import (
	"fmt"
	plumdebug "github.com/cyril-fl/plum/utils/debug"

	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/spf13/cobra"
)

// Delete removes the saved search of id or name the arg through PATCH /api/me, its notes kept.
func Delete(cobra *cobra.Command, args []string) error {
	asJSON, err := cobra.Flags().GetBool("json")
	if err != nil {
		return err
	}
	client, err := apiclient.Read().Client()
	if err != nil {
		return err
	}
	deleted, err := apiclient.SaveSearch(cobra.Context(), client, args[0], nil)
	if err != nil {
		return err
	}
	if asJSON {
		plumdebug.Json(deleted)
		return nil
	}
	fmt.Printf("Successfully deleted the search %s\n", deleted.Name)
	return nil
}
