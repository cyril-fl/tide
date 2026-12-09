package cmd

import (
	plumcliconfig "github.com/cyril-fl/plum/cli/config"
	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	cmdfork "github.com/cyril-fl/tide/v2/cli/cmd-fork"
	cmdmerge "github.com/cyril-fl/tide/v2/cli/cmd-merge"
	cmdrebase "github.com/cyril-fl/tide/v2/cli/cmd-rebase"
	cmdunmerge "github.com/cyril-fl/tide/v2/cli/cmd-unmerge"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/spf13/cobra"
)

// forkCommand is a root command of one note, by uuid or path: fork, merge, rebase and unmerge.
func forkCommand(params plumcliconfig.Cmdparams, run func(*cobra.Command, []string) error) *cobra.Command {
	command := &cobra.Command{
		Use:     params.Use,
		Short:   params.Short,
		Long:    params.Long,
		Example: params.Example,
		Args:    cobra.ExactArgs(1),
		RunE:    apiResolved(apiclient.NOTE, run),
	}
	plumcliutilsargs.Makeflags(command, params.Flags)
	return command
}

func init() {
	merge := forkCommand(cmd.Merge, cmdmerge.Merge)
	merge.MarkFlagsMutuallyExclusive("trash", "keep")
	cmdRoot.AddCommand(forkCommand(cmd.Fork, cmdfork.Fork), merge, forkCommand(cmd.Rebase, cmdrebase.Rebase), forkCommand(cmd.Unmerge, cmdunmerge.Unmerge))
}
