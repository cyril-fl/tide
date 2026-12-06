package cmd

import (
	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	cmdrestore "github.com/cyril-fl/tide/v2/cli/cmd-restore"
	cmdtrash "github.com/cyril-fl/tide/v2/cli/cmd-trash"
	"github.com/spf13/cobra"
)

var cmdTrash = &cobra.Command{
	Use:     cmd.Trash.Use,
	Short:   cmd.Trash.Short,
	Long:    cmd.Trash.Long,
	Example: cmd.Trash.Example,
	Args:    cobra.NoArgs,
	RunE:    cmdtrash.Trash,
}

var cmdTrashEmpty = &cobra.Command{
	Use:     cmd.TrashEmpty.Use,
	Short:   cmd.TrashEmpty.Short,
	Long:    cmd.TrashEmpty.Long,
	Example: cmd.TrashEmpty.Example,
	Args:    cobra.MaximumNArgs(1),
	RunE:    cmdtrash.Empty,
}

var cmdRestore = &cobra.Command{
	Use:     cmd.Restore.Use,
	Short:   cmd.Restore.Short,
	Long:    cmd.Restore.Long,
	Example: cmd.Restore.Example,
	Args:    cobra.MinimumNArgs(1),
	RunE:    cmdrestore.Restore,
}

func init() {
	plumcliutilsargs.Makeflags(cmdTrash, cmd.Trash.Flags)
	plumcliutilsargs.Makeflags(cmdTrashEmpty, cmd.TrashEmpty.Flags)
	plumcliutilsargs.Makeflags(cmdRestore, cmd.Restore.Flags)

	cmdTrash.AddCommand(cmdTrashEmpty)

	cmdRoot.AddCommand(cmdTrash, cmdRestore)
}
