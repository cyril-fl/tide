package cmdfork

import (
	"fmt"

	plumdebug "github.com/cyril-fl/plum/utils/debug"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/spf13/cobra"
)

// Fork makes a fork of the note beside it, from its current text, through POST /api/notes/{id}/forks.
func Fork(cobra *cobra.Command, args []string) error {
	asJSON, err := cobra.Flags().GetBool("json")
	if err != nil {
		return err
	}
	client, err := apiclient.Read().Client()
	if err != nil {
		return err
	}
	note, err := apiclient.Decode[apiclient.ReaditemResult](client.GetApiNotesId(cobra.Context(), args[0]))
	if err != nil {
		return err
	}
	fork, err := apiclient.Decode[apiclient.DomainItem](client.PostApiNotesIdForks(cobra.Context(), args[0], apiclient.ForknoteBody{Content: apiclient.Deref(note.Content)}))
	if err != nil {
		return err
	}
	if asJSON {
		plumdebug.Json(fork)
		return nil
	}
	fmt.Printf("Successfully created fork %q (%s)\n", string(fork.Title), fork.Id)
	return nil
}
