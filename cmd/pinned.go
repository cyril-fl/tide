package cmd

import (
	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	cmdpinned "github.com/cyril-fl/tide/v2/cli/cmd-pinned"
	"github.com/spf13/cobra"
)

var cmdPinned = &cobra.Command{
	Use:     cmd.Pinned.Use,
	Short:   cmd.Pinned.Short,
	Long:    cmd.Pinned.Long,
	Example: cmd.Pinned.Example,
	Args:    cobra.NoArgs,
	RunE:    cmdpinned.Pinned,
}

func init() {
	plumcliutilsargs.Makeflags(cmdPinned, cmd.Pinned.Flags)

	cmdRoot.AddCommand(cmdPinned)
}
