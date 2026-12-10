package cmdmerge

import (
	"errors"
	"fmt"
	"os"

	"charm.land/huh/v2"
	plumdebug "github.com/cyril-fl/plum/utils/debug"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/cyril-fl/tide/v2/cli/services/forkmerge"
	"github.com/cyril-fl/tide/v2/core/services/huhform"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

var errAsk = errors.New("the account asks after each merge: give --trash or --keep")

// interactive tells whether a question can be asked: a terminal on both sides. A var for the tests.
var interactive = func() bool { return term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd())) }

// Merge brings the fork into its original, through POST /api/notes/{id}/merge. With conflicts it writes nothing and
// lists them; --content gives the merged text as is. The fork is then trashed or kept as --trash, --keep or the
// account's after_merge says. The API refuses (409) when the original changed, is locked or in the trash.
func Merge(cobra *cobra.Command, args []string) error {
	flags := cobra.Flags()
	asJSON, _ := flags.GetBool("json")
	client, err := apiclient.Read().Client()
	if err != nil {
		return err
	}
	sides, err := forkmerge.Read(cobra.Context(), client, args[0])
	if err != nil {
		return err
	}
	text, err := forkmerge.Text(cobra, client, sides, apiclient.Fork)
	if err != nil {
		return err
	}
	trash, err := trashFork(cobra, client, asJSON)
	if err != nil {
		return err
	}
	original, err := apiclient.Decode[apiclient.ReaditemResult](client.PostApiNotesIdMerge(cobra.Context(), args[0], apiclient.ForknoteMergeBody{
		Content: text, Base: apiclient.Deref(sides.Fork.Content), UpdatedAt: forkmerge.Version(sides.Origin.Item), Trash: &trash,
	}))
	if err != nil {
		return fmt.Errorf("cannot merge: %w", err)
	}
	if asJSON {
		plumdebug.Json(original)
		return nil
	}
	fmt.Printf("Successfully merged into %q (%s)\n", string(original.Item.Title), original.Item.Id)
	return nil
}

// trashFork tells whether the fork goes to the trash: --trash or --keep, else the account's after_merge, asked in a
// terminal (not with --json) when it is "ask".
func trashFork(cobra *cobra.Command, client *apiclient.ClientWithResponses, asJSON bool) (bool, error) {
	flags := cobra.Flags()
	if flags.Changed("trash") || flags.Changed("keep") {
		return flags.GetBool("trash")
	}
	me, err := apiclient.Decode[apiclient.DomainUser](client.GetApiMe(cobra.Context()))
	if err != nil {
		return false, err
	}
	if me.AfterMerge != "ask" {
		return me.AfterMerge == "delete", nil
	}
	if asJSON || !interactive() {
		return false, errAsk
	}
	trash := false
	err = huhform.New(huh.NewConfirm().Title("Trash the fork after the merge?").Value(&trash)).Run()
	return trash, err
}
