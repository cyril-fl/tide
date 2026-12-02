package cmddeletesnippet

import (
	"fmt"

	plumdebug "github.com/cyril-fl/plum/utils/debug"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/spf13/cobra"
)

// Delete removes the snippet named by the arg through PATCH /api/me, the others kept; --json prints it.
func Delete(cobra *cobra.Command, args []string) error {
	client, err := apiclient.Read().Client()
	if err != nil {
		return err
	}
	asJSON, err := cobra.Flags().GetBool("json")
	if err != nil {
		return err
	}
	snippet, err := apiclient.SaveSnippet(cobra.Context(), client, args[0], "", true)
	if err != nil {
		return err
	}
	if asJSON {
		plumdebug.Json(snippet)
		return nil
	}
	fmt.Printf("Successfully deleted the snippet %s\n", args[0])
	return nil
}
