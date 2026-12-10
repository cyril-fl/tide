package cmdrebase

import (
	"fmt"

	plumdebug "github.com/cyril-fl/plum/utils/debug"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/cyril-fl/tide/v2/cli/services/forkmerge"
	"github.com/spf13/cobra"
)

// Rebase brings the changes of the original into the fork, through POST /api/notes/{id}/rebase. With conflicts it
// writes nothing and lists them; --content gives the rebased text as is. The API refuses (409) when the fork changed,
// is locked or in the trash.
func Rebase(cobra *cobra.Command, args []string) error {
	asJSON, err := cobra.Flags().GetBool("json")
	if err != nil {
		return err
	}
	client, err := apiclient.Read().Client()
	if err != nil {
		return err
	}
	sides, err := forkmerge.Read(cobra.Context(), client, args[0])
	if err != nil {
		return err
	}
	text, err := forkmerge.Text(cobra, client, sides, apiclient.Rebase)
	if err != nil {
		return err
	}
	fork, err := apiclient.Decode[apiclient.ReaditemResult](client.PostApiNotesIdRebase(cobra.Context(), args[0], apiclient.ForknoteRebaseBody{
		Content: text, Base: apiclient.Deref(sides.Origin.Content), UpdatedAt: forkmerge.Version(sides.Fork.Item),
	}))
	if err != nil {
		return fmt.Errorf("cannot rebase: %w", err)
	}
	if asJSON {
		plumdebug.Json(fork)
		return nil
	}
	fmt.Printf("Successfully rebased %q (%s) on its original\n", string(fork.Item.Title), fork.Item.Id)
	return nil
}
