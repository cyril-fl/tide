package cmdcreatenote

import (
	"context"
	"fmt"
	plumdebug "github.com/cyril-fl/plum/utils/debug"

	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	millflagscreatenote "github.com/cyril-fl/tide/v2/cli/cmd-create-note/services/mill"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/cyril-fl/tide/v2/config"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// Create resolves the note from flags (and a form for what is missing), then saves it through POST /api/notes.
func Create(cobra *cobra.Command, args []string) error {
	return run(cobra.Context(), cobra.Flags())
}

// Interactive creates a note in the form, inside parentID ("" = root).
func Interactive(ctx context.Context, parentID string) error {
	flags, err := parentFlags(parentID)
	if err != nil {
		return err
	}
	return run(ctx, flags)
}

func run(ctx context.Context, flags *pflag.FlagSet) error {
	client, err := apiclient.Read().Client()
	if err != nil {
		return err
	}
	resolver := millflagscreatenote.New(millflagscreatenote.Template{Ctx: ctx, Client: client, Flags: flags})
	input := resolver.Resolve()
	if resolver.HasErr() {
		return resolver.GetErr()
	}

	response, err := client.PostApiNotesWithResponse(ctx, apiclient.CreatenoteInput{Content: input.Content, ParentId: &input.ParentID, Tags: &input.Tags})
	if err != nil {
		return err
	}
	if response.JSON201 == nil {
		return apiclient.Fail(response.HTTPResponse, response.Body)
	}
	asJSON, _ := flags.GetBool("json")
	note := *response.JSON201
	if !asJSON {
		fmt.Printf("Successfully created note %q (%s)\n", string(note.Title), note.Id)
	}
	if note, err = pinAndLock(ctx, client, note, flags, !asJSON); err == nil && asJSON {
		plumdebug.Json(note)
	}
	return err
}

// pinAndLock applies --pin and --lock through PATCH /api/notes/{id}, as edit note does, once the note exists, and
// gives the note as the API left it.
func pinAndLock(ctx context.Context, client *apiclient.ClientWithResponses, note apiclient.DomainItem, flags *pflag.FlagSet, say bool) (apiclient.DomainItem, error) {
	id := note.Id
	pin, lock := flags.Changed("pin"), flags.Changed("lock")
	if !pin && !lock {
		return note, nil
	}
	var input apiclient.EditnoteBody
	if pin {
		input.Pinned = &pin
	}
	if lock {
		input.Readonly = &lock
	}
	response, err := client.PatchApiNotesIdWithResponse(ctx, id, input)
	if err == nil && response.JSON200 == nil {
		err = apiclient.Fail(response.HTTPResponse, response.Body)
	}
	if err != nil {
		return note, fmt.Errorf("note %s was created but not pinned or locked: %w", id, err)
	}
	if !say {
		return response.JSON200.Item, nil
	}
	if pin {
		fmt.Printf("Successfully pinned note %s\n", id)
	}
	if lock {
		fmt.Printf("Successfully locked note %s\n", id)
	}
	return response.JSON200.Item, nil
}

// parentFlags declares the add flags with only --parent set: the mill asks for the rest.
func parentFlags(parentID string) (*pflag.FlagSet, error) {
	cmd := &cobra.Command{}
	plumcliutilsargs.Makeflags(cmd, config.Current.Commands.CLI.CreateNote.Flags)
	if parentID == "" {
		return cmd.Flags(), nil
	}
	return cmd.Flags(), cmd.Flags().Set("parent", parentID)
}
