package cmddeletetoken

import (
	"fmt"
	plumdebug "github.com/cyril-fl/plum/utils/debug"
	"net/http"

	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/spf13/cobra"
)

// Delete revokes an API token through DELETE /api/me/tokens/{id}.
func Delete(cobra *cobra.Command, args []string) error {
	asJSON, err := cobra.Flags().GetBool("json")
	if err != nil {
		return err
	}
	client, err := apiclient.Read().Client()
	if err != nil {
		return err
	}
	response, err := client.DeleteApiMeTokensIdWithResponse(cobra.Context(), args[0])
	if err != nil {
		return err
	}
	if response.StatusCode() != http.StatusNoContent {
		return apiclient.Fail(response.HTTPResponse, response.Body)
	}
	if asJSON {
		plumdebug.Json(map[string]string{"id": args[0]}) // the API answers nothing: the token revoked
		return nil
	}
	fmt.Println("Successfully revoked the token")
	return nil
}
