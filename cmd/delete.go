package cmd

import (
	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	"github.com/spf13/cobra"

	cmddeletefolder "github.com/cyril-fl/tide/v2/cli/cmd-delete-folder"
	cmddeletenote "github.com/cyril-fl/tide/v2/cli/cmd-delete-note"
	cmddeletesearch "github.com/cyril-fl/tide/v2/cli/cmd-delete-search"
	cmddeleteskill "github.com/cyril-fl/tide/v2/cli/cmd-delete-skill"
	cmddeletesnippet "github.com/cyril-fl/tide/v2/cli/cmd-delete-snippet"
	cmddeletetag "github.com/cyril-fl/tide/v2/cli/cmd-delete-tag"
	cmddeletetoken "github.com/cyril-fl/tide/v2/cli/cmd-delete-token"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
)

var cmdDelete = &cobra.Command{
	Use:     cmd.Delete.Use,
	Short:   cmd.Delete.Short,
	Long:    cmd.Delete.Long,
	Example: cmd.Delete.Example,
}

var cmdDeleteNote = &cobra.Command{
	Use:     cmd.DeleteNote.Use,
	Short:   cmd.DeleteNote.Short,
	Long:    cmd.DeleteNote.Long,
	Example: cmd.DeleteNote.Example,
	Args:    cobra.MinimumNArgs(1),
	RunE:    apiResolved(apiclient.NOTE, cmddeletenote.Delete),
}

var cmdDeleteFloder = &cobra.Command{
	Use:     cmd.DeleteFolder.Use,
	Short:   cmd.DeleteFolder.Short,
	Long:    cmd.DeleteFolder.Long,
	Example: cmd.DeleteFolder.Example,
	Args:    cobra.MinimumNArgs(1),
	RunE:    apiResolved(apiclient.FOLDER, cmddeletefolder.Delete),
}

var cmdDeleteTag = &cobra.Command{
	Use:     cmd.DeleteTag.Use,
	Short:   cmd.DeleteTag.Short,
	Long:    cmd.DeleteTag.Long,
	Example: cmd.DeleteTag.Example,
	Args:    cobra.MinimumNArgs(1),
	RunE:    cmddeletetag.Delete,
}

var cmdDeleteToken = &cobra.Command{
	Use:     cmd.DeleteToken.Use,
	Short:   cmd.DeleteToken.Short,
	Long:    cmd.DeleteToken.Long,
	Example: cmd.DeleteToken.Example,
	Args:    cobra.ExactArgs(1),
	RunE:    cmddeletetoken.Delete,
}

var cmdDeleteSnippet = &cobra.Command{
	Use:     cmd.DeleteSnippet.Use,
	Short:   cmd.DeleteSnippet.Short,
	Long:    cmd.DeleteSnippet.Long,
	Example: cmd.DeleteSnippet.Example,
	Args:    cobra.ExactArgs(1),
	RunE:    cmddeletesnippet.Delete,
}

var cmdDeleteSkill = &cobra.Command{
	Use:     cmd.DeleteSkill.Use,
	Short:   cmd.DeleteSkill.Short,
	Long:    cmd.DeleteSkill.Long,
	Example: cmd.DeleteSkill.Example,
	Args:    cobra.ExactArgs(1),
	RunE:    cmddeleteskill.Delete,
}

var cmdDeleteSearch = &cobra.Command{
	Use:     cmd.DeleteSearch.Use,
	Short:   cmd.DeleteSearch.Short,
	Long:    cmd.DeleteSearch.Long,
	Example: cmd.DeleteSearch.Example,
	Args:    cobra.ExactArgs(1),
	RunE:    cmddeletesearch.Delete,
}

func init() {
	plumcliutilsargs.Makeflags(cmdDeleteTag, cmd.DeleteTag.Flags)
	plumcliutilsargs.Makeflags(cmdDeleteSnippet, cmd.DeleteSnippet.Flags)
	plumcliutilsargs.Makeflags(cmdDeleteSkill, cmd.DeleteSkill.Flags)
	plumcliutilsargs.Makeflags(cmdDeleteNote, cmd.DeleteNote.Flags)
	plumcliutilsargs.Makeflags(cmdDeleteFloder, cmd.DeleteFolder.Flags)
	plumcliutilsargs.Makeflags(cmdDeleteSearch, cmd.DeleteSearch.Flags)
	plumcliutilsargs.Makeflags(cmdDeleteToken, cmd.DeleteToken.Flags)
	cmdDelete.AddCommand(cmdDeleteNote, cmdDeleteFloder, cmdDeleteTag, cmdDeleteSnippet, cmdDeleteSkill, cmdDeleteSearch, cmdDeleteToken)
	cmdRoot.AddCommand(cmdDelete)
}
