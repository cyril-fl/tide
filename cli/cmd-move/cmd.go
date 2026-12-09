package cmdmove

import (
	"fmt"
	"github.com/cyril-fl/tide/v2/core/services/screen"

	millflagsmove "github.com/cyril-fl/tide/v2/cli/cmd-move/services/mill"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/spf13/cobra"
)

// Move puts notes and folders into the --parent folder, or at the root without it, through POST /api/move.
func Move(cobra *cobra.Command, args []string) error {
	asJSON, err := cobra.Flags().GetBool("json")
	if err != nil {
		return err
	}
	client, err := apiclient.Read().Client()
	if err != nil {
		return err
	}
	resolver := millflagsmove.New(millflagsmove.Template{Ctx: cobra.Context(), Client: client, Flags: cobra.Flags(), IDs: args})
	input := resolver.Resolve()
	if resolver.HasErr() {
		return resolver.GetErr()
	}

	response, err := apiclient.Decode[[]apiclient.DomainItem](client.PostApiMove(cobra.Context(), apiclient.MoveitemsInput{Ids: input.IDs, ParentId: &input.ParentID}))
	if err != nil {
		return err
	}
	if asJSON {
		screen.PrintJSON(response)
		return nil
	}
	fmt.Printf("Successfully moved %d item(s)\n", len(response))
	return nil
}
