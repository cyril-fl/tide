package cmdcreateskill

import (
	"fmt"

	plumdebug "github.com/cyril-fl/plum/utils/debug"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/spf13/cobra"
)

// Create saves the agent skill named by the arg with --content and --description, replacing one of that name (its
// description kept when none is given), through PATCH /api/me; --json prints it.
func Create(cobra *cobra.Command, args []string) error {
	content, err := cobra.Flags().GetString("content")
	if err != nil {
		return err
	}
	description, err := cobra.Flags().GetString("description")
	if err != nil {
		return err
	}
	asJSON, err := cobra.Flags().GetBool("json")
	if err != nil {
		return err
	}
	client, err := apiclient.Read().Client()
	if err != nil {
		return err
	}
	skill, err := apiclient.SaveSkill(cobra.Context(), client, args[0], description, content, false)
	if err != nil {
		return err
	}
	if asJSON {
		plumdebug.Json(skill)
		return nil
	}
	fmt.Printf("Successfully saved the skill %s\n", args[0])
	return nil
}
