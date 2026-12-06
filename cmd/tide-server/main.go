// tide-server is the only binary on the base and Silo: the API and the web app, and the commands of its admin.
// The CLI, tide, is a client of its API.
package main

import (
	"errors"
	"fmt"
	"os"

	"charm.land/huh/v2"
	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	"github.com/cyril-fl/tide/v2/cli/services/usage"
	"github.com/cyril-fl/tide/v2/config"
	cmdadmin "github.com/cyril-fl/tide/v2/core/server/cmd-admin"
	cmdserve "github.com/cyril-fl/tide/v2/core/server/cmd-serve"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/createschema"
	"github.com/spf13/cobra"
)

var cmd = config.Current.Commands.Server

var cmdRoot = &cobra.Command{
	Use:           cmd.Root.Use,
	Short:         cmd.Root.Short,
	Long:          cmd.Root.Long,
	Version:       config.Version(),
	SilenceUsage:  true,
	SilenceErrors: true,

	// Runs before every subcommand: schema creation is idempotent (IF NOT EXISTS), and user add may come before the
	// first serve.
	PersistentPreRunE: func(cobra *cobra.Command, args []string) error {
		if !needsDb(cobra) {
			return nil
		}
		env := postgrey.NewEnvironment()
		env.ReadEnv()
		postgrey.SetDb(env.Connect())

		schema := createschema.Process(cobra.Context(), postgrey.GetDb())
		schema.Run()
		if schema.HasErr() {
			return schema.GetErr()
		}
		return nil
	},
	PersistentPostRunE: func(cobra *cobra.Command, args []string) error {
		if db := postgrey.GetDb(); db != nil {
			return db.Close()
		}
		return nil
	},
	RunE: func(cobra *cobra.Command, args []string) error {
		return cobra.Help()
	},
}

var cmdServe = &cobra.Command{
	Use:     cmd.Serve.Use,
	Short:   cmd.Serve.Short,
	Long:    cmd.Serve.Long,
	Example: cmd.Serve.Example,
	Args:    cobra.NoArgs,
	RunE:    cmdserve.Serve,
}

var cmdUser = &cobra.Command{
	Use:   cmd.User.Use,
	Short: cmd.User.Short,
}

var cmdUserAdd = &cobra.Command{
	Use:     cmd.UserAdd.Use,
	Short:   cmd.UserAdd.Short,
	Long:    cmd.UserAdd.Long,
	Example: cmd.UserAdd.Example,
	Args:    cobra.ExactArgs(1),
	RunE:    cmdadmin.AddUser,
}

// Hidden: a tool to measure the app, not something an admin needs.
var cmdUserPerf = &cobra.Command{
	Use:     cmd.UserPerf.Use,
	Short:   cmd.UserPerf.Short,
	Long:    cmd.UserPerf.Long,
	Example: cmd.UserPerf.Example,
	Args:    cobra.RangeArgs(1, 2),
	Hidden:  true,
	RunE:    cmdadmin.SeedPerf,
}

var cmdUserResetPassword = &cobra.Command{
	Use:     cmd.UserResetPassword.Use,
	Short:   cmd.UserResetPassword.Short,
	Long:    cmd.UserResetPassword.Long,
	Example: cmd.UserResetPassword.Example,
	Args:    cobra.ExactArgs(1),
	RunE:    cmdadmin.ResetPassword,
}

var cmdUserList = &cobra.Command{
	Use:     cmd.UserList.Use,
	Short:   cmd.UserList.Short,
	Long:    cmd.UserList.Long,
	Example: cmd.UserList.Example,
	Args:    cobra.NoArgs,
	RunE:    cmdadmin.ListUsers,
}

var cmdUserDisable = &cobra.Command{
	Use:     cmd.UserDisable.Use,
	Short:   cmd.UserDisable.Short,
	Long:    cmd.UserDisable.Long,
	Example: cmd.UserDisable.Example,
	Args:    cobra.ExactArgs(1),
	RunE:    cmdadmin.DisableUser,
}

var cmdUserEnable = &cobra.Command{
	Use:     cmd.UserEnable.Use,
	Short:   cmd.UserEnable.Short,
	Long:    cmd.UserEnable.Long,
	Example: cmd.UserEnable.Example,
	Args:    cobra.ExactArgs(1),
	RunE:    cmdadmin.EnableUser,
}

var cmdUserRevoke = &cobra.Command{
	Use:     cmd.UserRevoke.Use,
	Short:   cmd.UserRevoke.Short,
	Long:    cmd.UserRevoke.Long,
	Example: cmd.UserRevoke.Example,
	Args:    cobra.ExactArgs(1),
	RunE:    cmdadmin.RevokeSessions,
}

var cmdUserSessions = &cobra.Command{
	Use:     cmd.UserSessions.Use,
	Short:   cmd.UserSessions.Short,
	Long:    cmd.UserSessions.Long,
	Example: cmd.UserSessions.Example,
	Args:    cobra.ExactArgs(1),
	RunE:    cmdadmin.Sessions,
}

var cmdUserPlan = &cobra.Command{
	Use:     cmd.UserPlan.Use,
	Short:   cmd.UserPlan.Short,
	Long:    cmd.UserPlan.Long,
	Example: cmd.UserPlan.Example,
	Args:    cobra.ExactArgs(2),
	RunE:    cmdadmin.SetPlan,
}

var cmdUserPurge = &cobra.Command{
	Use:     cmd.UserPurge.Use,
	Short:   cmd.UserPurge.Short,
	Long:    cmd.UserPurge.Long,
	Example: cmd.UserPurge.Example,
	Args:    cobra.ExactArgs(1),
	RunE:    cmdadmin.PurgeUser,
}

var cmdUserDelete = &cobra.Command{
	Use:     cmd.UserDelete.Use,
	Short:   cmd.UserDelete.Short,
	Long:    cmd.UserDelete.Long,
	Example: cmd.UserDelete.Example,
	Args:    cobra.ExactArgs(1),
	RunE:    cmdadmin.DeleteUser,
}

var cmdRotateSecret = &cobra.Command{
	Use:     cmd.RotateSecret.Use,
	Short:   cmd.RotateSecret.Short,
	Long:    cmd.RotateSecret.Long,
	Example: cmd.RotateSecret.Example,
	Args:    cobra.NoArgs,
	RunE:    cmdadmin.RotateSecret,
}

var cmdAdmin = &cobra.Command{
	Use:     cmd.Admin.Use,
	Short:   cmd.Admin.Short,
	Long:    cmd.Admin.Long,
	Example: cmd.Admin.Example,
	Args:    cobra.NoArgs,
	RunE:    cmdadmin.Admin,
}

var cmdSettings = &cobra.Command{
	Use:     cmd.Settings.Use,
	Short:   cmd.Settings.Short,
	Long:    cmd.Settings.Long,
	Example: cmd.Settings.Example,
	Args:    cobra.NoArgs,
	RunE:    cmdadmin.Settings,
}

var cmdSettingsSet = &cobra.Command{
	Use:     cmd.SettingsSet.Use,
	Short:   cmd.SettingsSet.Short,
	Long:    cmd.SettingsSet.Long,
	Example: cmd.SettingsSet.Example,
	Args:    cobra.ExactArgs(2),
	RunE:    cmdadmin.SettingsSet,
}

var cmdStatus = &cobra.Command{
	Use:     cmd.Status.Use,
	Short:   cmd.Status.Short,
	Long:    cmd.Status.Long,
	Example: cmd.Status.Example,
	Args:    cobra.NoArgs,
	RunE:    cmdadmin.Status,
}

var cmdRestart = &cobra.Command{
	Use:       cmd.Restart.Use,
	Short:     cmd.Restart.Short,
	Long:      cmd.Restart.Long,
	Example:   cmd.Restart.Example,
	Args:      cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
	ValidArgs: []string{"api", "mcp"},
	RunE:      cmdadmin.Restart,
}

var cmdCleanup = &cobra.Command{
	Use:     cmd.Cleanup.Use,
	Short:   cmd.Cleanup.Short,
	Long:    cmd.Cleanup.Long,
	Example: cmd.Cleanup.Example,
	Args:    cobra.NoArgs,
	RunE:    cmdadmin.Cleanup,
}

var cmdActivity = &cobra.Command{
	Use:     cmd.Activity.Use,
	Short:   cmd.Activity.Short,
	Long:    cmd.Activity.Long,
	Example: cmd.Activity.Example,
	Args:    cobra.MaximumNArgs(1),
	RunE:    cmdadmin.Activity,
}

// needsDb is false for what only prints help or shell completion: those work with the base down.
func needsDb(command *cobra.Command) bool {
	if !command.HasParent() {
		return false
	}
	for ; command != nil; command = command.Parent() {
		switch command.Name() {
		case "completion", cobra.ShellCompRequestCmd, cobra.ShellCompNoDescRequestCmd:
			return false
		}
	}
	return true
}

func init() {
	plumcliutilsargs.Makeflags(cmdServe, cmd.Serve.Flags)
	plumcliutilsargs.Makeflags(cmdUserAdd, cmd.UserAdd.Flags)
	plumcliutilsargs.Makeflags(cmdUserPerf, cmd.UserPerf.Flags)
	plumcliutilsargs.Makeflags(cmdUserResetPassword, cmd.UserResetPassword.Flags)

	plumcliutilsargs.Makeflags(cmdUserList, cmd.UserList.Flags)
	plumcliutilsargs.Makeflags(cmdUserSessions, cmd.UserSessions.Flags)

	cmdUser.AddCommand(cmdUserAdd, cmdUserPerf, cmdUserResetPassword, cmdUserList, cmdUserDisable, cmdUserEnable, cmdUserRevoke, cmdUserSessions, cmdUserPlan, cmdUserPurge, cmdUserDelete)
	cmdSettings.AddCommand(cmdSettingsSet)
	cmdRoot.AddCommand(cmdServe, cmdUser, cmdRotateSecret, cmdSettings)
	plumcliutilsargs.Makeflags(cmdStatus, cmd.Status.Flags)
	plumcliutilsargs.Makeflags(cmdActivity, cmd.Activity.Flags)
	cmdRoot.AddCommand(cmdStatus, cmdRestart, cmdCleanup, cmdActivity, cmdAdmin)
}

func main() {
	usage.Apply(cmdRoot)
	err := cmdRoot.Execute()
	if errors.Is(err, huh.ErrUserAborted) {
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}
