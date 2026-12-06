package cmdtrash

import (
	"fmt"
	"net/http"

	"charm.land/huh/v2"
	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/cyril-fl/tide/v2/core/services/huhform"
	"github.com/cyril-fl/tide/v2/core/services/screen"
	"github.com/spf13/cobra"
)

// Empty deletes for good the whole trash (DELETE /api/trash), or the removal of the uuid given with what went with it
// (DELETE /api/trash/{id}), once confirmed: --yes answers for a script. Not on the MCP on purpose: an agent does not
// delete for good, it trashes and restores.
func Empty(cobra *cobra.Command, args []string) error {
	var yes, asJSON bool
	if err := plumcliutilsargs.GetBoolFlags(cobra, map[string]*bool{"yes": &yes, "json": &asJSON}); err != nil {
		return err
	}
	client, err := apiclient.Read().Client()
	if err != nil {
		return err
	}

	question, done := "Delete the whole trash for good?", "Successfully emptied the trash"
	if len(args) == 1 {
		question, done = "Delete this removal for good?", "Successfully deleted "+args[0]+" from the trash"
	}
	if !yes {
		confirmed := false
		if err := huhform.New(huh.NewConfirm().Title(question).Value(&confirmed)).Run(); err != nil || !confirmed {
			return err
		}
	}

	var removals []apiclient.ListtrashTrashed
	if asJSON {
		if removals, err = listed(cobra, client, args); err != nil {
			return err
		}
	}
	if err := remove(cobra, client, args); err != nil {
		return err
	}
	if asJSON {
		screen.PrintJSON(removals)
		return nil
	}
	fmt.Println(done)
	return nil
}

// listed gives the removals --json prints, as they were before the delete: the API answers 204.
func listed(cobra *cobra.Command, client *apiclient.ClientWithResponses, args []string) ([]apiclient.ListtrashTrashed, error) {
	all := 0
	trash, _, err := apiclient.Paged[[]apiclient.ListtrashTrashed](client.GetApiTrash(cobra.Context(), &apiclient.GetApiTrashParams{Limit: &all}))
	if err != nil || len(args) == 0 {
		return append([]apiclient.ListtrashTrashed{}, trash...), err
	}
	named := []apiclient.ListtrashTrashed{}
	for _, removal := range trash {
		if removal.Id == args[0] {
			named = append(named, removal)
		}
	}
	return named, nil
}

func remove(cobra *cobra.Command, client *apiclient.ClientWithResponses, args []string) error {
	if len(args) == 1 {
		result, err := client.DeleteApiTrashIdWithResponse(cobra.Context(), args[0])
		if err != nil {
			return err
		}
		if result.StatusCode() != http.StatusNoContent {
			return apiclient.Fail(result.HTTPResponse, result.Body)
		}
		return nil
	}
	result, err := client.DeleteApiTrashWithResponse(cobra.Context())
	if err != nil {
		return err
	}
	if result.StatusCode() != http.StatusNoContent {
		return apiclient.Fail(result.HTTPResponse, result.Body)
	}
	return nil
}
