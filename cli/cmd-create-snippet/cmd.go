package cmdcreatesnippet

import (
	"fmt"

	plumdebug "github.com/cyril-fl/plum/utils/debug"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/spf13/cobra"
)

// Create saves the snippet named by the arg with --content, replacing one of that name, through PATCH /api/me; --json
// prints it.
func Create(cobra *cobra.Command, args []string) error {
	content, err := cobra.Flags().GetString("content")
	if err != nil {
		return err
	}
	client, err := apiclient.Read().Client()
	if err != nil {
		return err
	}
	asJSON, err := cobra.Flags().GetBool("json")
	if err != nil {
		return err
	}
	snippet, err := apiclient.SaveSnippet(cobra.Context(), client, args[0], content, false)
	if err != nil {
		return err
	}
	if asJSON {
		plumdebug.Json(snippet)
		return nil
	}
	fmt.Printf("Successfully saved the snippet %s\n", args[0])
	return nil
}
