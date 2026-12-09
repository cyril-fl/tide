package cmdunmerge

import (
	"fmt"

	plumdebug "github.com/cyril-fl/plum/utils/debug"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/spf13/cobra"
)

// Unmerge puts the original back as it was before the last merge of the fork, through POST /api/notes/{id}/unmerge.
// The API refuses (409) with the reason: no merge to undo, the original locked, changed since or in the trash.
func Unmerge(cobra *cobra.Command, args []string) error {
	asJSON, err := cobra.Flags().GetBool("json")
	if err != nil {
		return err
	}
	client, err := apiclient.Read().Client()
	if err != nil {
		return err
	}
	original, err := apiclient.Decode[apiclient.ReaditemResult](client.PostApiNotesIdUnmerge(cobra.Context(), args[0]))
	if err != nil {
		return fmt.Errorf("cannot unmerge: %w", err)
	}
	if asJSON {
		plumdebug.Json(original)
		return nil
	}
	fmt.Printf("Successfully unmerged: %q (%s) is back as it was\n", string(original.Item.Title), original.Item.Id)
	return nil
}
