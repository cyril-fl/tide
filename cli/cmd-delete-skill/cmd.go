package cmddeleteskill

import (
	"fmt"

	plumdebug "github.com/cyril-fl/plum/utils/debug"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/spf13/cobra"
)

// Delete removes the agent skill named by the arg through PATCH /api/me, the others kept; --json prints it.
func Delete(cobra *cobra.Command, args []string) error {
	asJSON, err := cobra.Flags().GetBool("json")
	if err != nil {
		return err
	}
	client, err := apiclient.Read().Client()
	if err != nil {
		return err
	}
	skill, err := apiclient.SaveSkill(cobra.Context(), client, args[0], "", "", true)
	if err != nil {
		return err
	}
	if asJSON {
		plumdebug.Json(skill)
		return nil
	}
	fmt.Printf("Successfully deleted the skill %s\n", args[0])
	return nil
}
