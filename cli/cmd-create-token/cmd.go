package cmdcreatetoken

import (
	"fmt"
	plumdebug "github.com/cyril-fl/plum/utils/debug"
	"os"
	"time"

	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/spf13/cobra"
)

// Create makes an API token through POST /api/me/tokens and prints it alone on stdout, for TOKEN=$(tide add token x):
// the server never shows it again.
func Create(cobra *cobra.Command, args []string) error {
	expires, err := cobra.Flags().GetString("expires")
	if err != nil {
		return err
	}
	readOnly, err := cobra.Flags().GetBool("read-only")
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
	lifetime := apiclient.CreateapitokenInputExpiresIn(expires)
	response, err := apiclient.Decode[apiclient.CreateapitokenResult](client.PostApiMeTokens(cobra.Context(), apiclient.CreateapitokenInput{Name: args[0], ExpiresIn: &lifetime, ReadOnly: &readOnly}))
	if err != nil {
		return err
	}

	if asJSON {
		plumdebug.Json(response)
		return nil
	}
	until := "never expires"
	if response.ApiToken.ExpiresAt != nil {
		if at, err := time.Parse(time.RFC3339, *response.ApiToken.ExpiresAt); err == nil {
			until = "expires on " + at.Local().Format(time.DateOnly)
		}
	}
	fmt.Fprintf(os.Stderr, "Token %q %s. Copy it now, it is not shown again:\n", response.ApiToken.Name, until)
	fmt.Println(response.Token)
	return nil
}
