package cmd

import (
	plumcliconfig "github.com/cyril-fl/plum/cli/config"
	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	cmdfork "github.com/cyril-fl/tide/v2/cli/cmd-fork"
	cmdunmerge "github.com/cyril-fl/tide/v2/cli/cmd-unmerge"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/spf13/cobra"
)

// forkCommand is a root command of one note, by uuid or path: fork and unmerge.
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
	cmdRoot.AddCommand(forkCommand(cmd.Fork, cmdfork.Fork), forkCommand(cmd.Unmerge, cmdunmerge.Unmerge))
}
