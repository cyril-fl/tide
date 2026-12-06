// Package cmdadmin holds the commands of the server's admin, on the base: create, list, disable and log out accounts,
// reset their password and change the server's secret and its settings.
package cmdadmin

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"charm.land/huh/v2"
	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	plumdebug "github.com/cyril-fl/plum/utils/debug"
	"github.com/cyril-fl/tide/v2/config"
	"github.com/cyril-fl/tide/v2/core/domain"
	cmdserve "github.com/cyril-fl/tide/v2/core/server/cmd-serve"
	"github.com/cyril-fl/tide/v2/core/services/huhform"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/adduser"
	"github.com/cyril-fl/tide/v2/core/services/process/deleteuser"
	"github.com/cyril-fl/tide/v2/core/services/process/disableuser"
	"github.com/cyril-fl/tide/v2/core/services/process/editserversettings"
	"github.com/cyril-fl/tide/v2/core/services/process/edituser"
	"github.com/cyril-fl/tide/v2/core/services/process/enableuser"
	"github.com/cyril-fl/tide/v2/core/services/process/listactivity"
	"github.com/cyril-fl/tide/v2/core/services/process/listusers"
	"github.com/cyril-fl/tide/v2/core/services/process/purgeaccount"
	"github.com/cyril-fl/tide/v2/core/services/process/readserversettings"
	"github.com/cyril-fl/tide/v2/core/services/process/resetpassword"
	"github.com/cyril-fl/tide/v2/core/services/process/restartserver"
	"github.com/cyril-fl/tide/v2/core/services/process/revokesessions"
	"github.com/cyril-fl/tide/v2/core/services/process/rotatesecret"
	"github.com/cyril-fl/tide/v2/core/services/process/seedperf"
	"github.com/cyril-fl/tide/v2/core/services/silo"
	"github.com/cyril-fl/tide/v2/core/services/style"
	"github.com/spf13/cobra"
	"github.com/uptrace/bun"
	"time"
)

// ErrNotFound is an account name that matches none.
var ErrNotFound = errors.New("account not found")

// AddUser creates an account.
func AddUser(cobra *cobra.Command, args []string) error {
	password, err := newPassword(cobra)
	if err != nil {
		return err
	}

	process := adduser.Process(cobra.Context(), postgrey.GetDb(), adduser.Input{Name: args[0], Password: password})
	process.Run()
	if process.HasErr() {
		return process.GetErr()
	}
	fmt.Printf("Successfully created account %s\n", process.GetResult().Name)
	return nil
}

// SeedPerf creates an account of generated notes, 50,000 unless args[1] says otherwise, to measure the app at scale.
func SeedPerf(cobra *cobra.Command, args []string) error {
	notes := 50000
	if len(args) == 2 {
		var err error
		if notes, err = strconv.Atoi(args[1]); err != nil || notes < 1 {
			return fmt.Errorf("notes: %q is not a positive number", args[1])
		}
	}
	password, err := newPassword(cobra)
	if err != nil {
		return err
	}

	process := seedperf.Process(cobra.Context(), postgrey.GetDb(), seedperf.Input{Name: args[0], Password: password, Notes: notes})
	process.Run()
	if process.HasErr() {
		return process.GetErr()
	}
	if created, count := process.GetResult(); created {
		fmt.Printf("Successfully created account %s with %d notes\n", args[0], count)
	} else {
		fmt.Printf("Account %s exists: nothing done\n", args[0])
	}
	return nil
}

// ResetPassword gives an account a new password and logs all its devices out: for a forgotten one.
func ResetPassword(cobra *cobra.Command, args []string) error {
	password, err := newPassword(cobra)
	if err != nil {
		return err
	}

	process := resetpassword.Process(cobra.Context(), postgrey.GetDb(), args[0], password)
	process.Run()
	if process.HasErr() {
		return process.GetErr()
	}
	fmt.Printf("Successfully reset the password of %s: log in again on every device\n", args[0])
	return nil
}

// RotateSecret seals the keys of the accounts by TIDE_SECRET, in place of TIDE_OLD_SECRET.
func RotateSecret(cobra *cobra.Command, args []string) error {
	process := rotatesecret.Process(cobra.Context(), postgrey.GetDb(), os.Getenv(config.Env("OLD_SECRET")))
	process.Run()
	if process.HasErr() {
		return process.GetErr()
	}
	fmt.Printf("Successfully sealed %d account keys by the new %s: put it in .env.docker too, then make api\n", process.GetResult(), config.Env("SECRET"))
	return nil
}

// ListUsers prints every account with its plan, admin flag, activity, notes and sessions, or as JSON with --json.
func ListUsers(cobra *cobra.Command, args []string) error {
	var asJSON bool
	if err := plumcliutilsargs.GetBoolFlags(cobra, map[string]*bool{"json": &asJSON}); err != nil {
		return err
	}

	process := listusers.Process(cobra.Context(), postgrey.GetDb())
	process.Run()
	if process.HasErr() {
		return process.GetErr()
	}
	if asJSON {
		plumdebug.Json(process.GetResult())
		return nil
	}

	// The columns of the Accounts screen (accountColumns), then the two the screen leaves to the sheet of an account.
	cells := [][]string{append(slices.Clone(accountColumns), "Sessions", "Tokens")}
	for _, row := range process.GetResult() {
		cells = append(cells, []string{row.Name, row.Plan, statusWord(row), strconv.Itoa(row.Notes), size(row.Storage()),
			row.CreatedAt.Local().Format(time.DateOnly), lastActive(row.LastActive), strconv.Itoa(row.Sessions), strconv.Itoa(row.Tokens)})
	}
	fmt.Print(style.Table(cells, -1, 0))
	return nil
}

func lastActive(at time.Time) string {
	if at.IsZero() {
		return "-"
	}
	return at.Local().Format("2006-01-02 15:04")
}

// DisableUser refuses an account to log in and its sessions and tokens, keeping its data.
func DisableUser(cobra *cobra.Command, args []string) error {
	process := disableuser.Process(cobra.Context(), postgrey.GetDb(), args[0])
	process.Run()
	if process.HasErr() {
		return process.GetErr()
	}
	fmt.Printf("Successfully disabled %s: it cannot log in and its sessions and tokens are refused (user enable gives it back)\n", args[0])
	return nil
}

// EnableUser gives a disabled account back.
func EnableUser(cobra *cobra.Command, args []string) error {
	process := enableuser.Process(cobra.Context(), postgrey.GetDb(), args[0])
	process.Run()
	if process.HasErr() {
		return process.GetErr()
	}
	fmt.Printf("Successfully enabled %s\n", args[0])
	return nil
}

// RevokeSessions logs an account out of every device: its sessions and tokens are deleted.
func RevokeSessions(cobra *cobra.Command, args []string) error {
	process := revokesessions.Process(cobra.Context(), postgrey.GetDb(), args[0])
	process.Run()
	if process.HasErr() {
		return process.GetErr()
	}
	result := process.GetResult()
	fmt.Printf("Successfully revoked %d sessions and %d tokens of %s\n", result.Sessions, result.Tokens, args[0])
	return nil
}

// SetPlan changes the plan of an account, args[0] its name and args[1] the plan.
func SetPlan(cobra *cobra.Command, args []string) error {
	plan, err := setPlan(cobra.Context(), postgrey.GetDb(), args[0], args[1])
	if err != nil {
		return err
	}
	fmt.Printf("Successfully changed the plan of %s to %s\n", args[0], plan)
	return nil
}

// findAccount resolves the name, whatever its case, to the id and the name as stored.
func findAccount(ctx context.Context, db bun.IDB, name string) (id, stored string, err error) {
	err = db.NewSelect().Model((*domain.User)(nil)).Column("id", "name").Where("lower(name) = lower(?)", strings.TrimSpace(name)).Scan(ctx, &id, &stored)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", fmt.Errorf("%w: %q", ErrNotFound, name)
	}
	return id, stored, err
}

// setPlan acts as the account named: edituser changes the account of the context, so the name is resolved to it first.
func setPlan(ctx context.Context, db bun.IDB, name, plan string) (string, error) {
	id, _, err := findAccount(ctx, db, name)
	if err != nil {
		return "", err
	}

	edit := edituser.Process(domain.WithUser(ctx, id), db, edituser.Input{Plan: &plan})
	edit.Run()
	if edit.HasErr() {
		return "", edit.GetErr()
	}
	return edit.GetResult().Plan, nil
}

// DeleteUser deletes an account for good, once its name is typed.
func DeleteUser(cobra *cobra.Command, args []string) error {
	ctx := cobra.Context()
	store, err := openSilo(ctx)
	if err != nil {
		return err
	}
	name, err := deleteAccount(ctx, postgrey.GetDb(), store, args[0])
	if err != nil {
		return err
	}
	fmt.Printf("Successfully deleted account %s\n", name)
	return nil
}

// PurgeUser empties an account, once its name is typed: its data goes, the account stays.
func PurgeUser(cobra *cobra.Command, args []string) error {
	name, err := purgeAccount(cobra.Context(), postgrey.GetDb(), args[0])
	if err != nil {
		return err
	}
	fmt.Printf("Successfully emptied account %s\n", name)
	return nil
}

// purgeAccount asks for the name of the account, then purges it and returns its name as stored.
func purgeAccount(ctx context.Context, db bun.IDB, name string) (string, error) {
	id, name, err := findAccount(ctx, db, name)
	if err != nil {
		return "", err
	}
	if err := typeName(name, "delete every note, folder, tag and image for good and empty its snippets and saved searches: the account, its sessions, tokens and journal stay, nothing comes back"); err != nil {
		return "", err
	}

	process := purgeaccount.Process(domain.WithUser(ctx, id), db)
	process.Run()
	return name, errOf(process)
}

// openSilo is silo.New, a variable for the tests.
var openSilo = silo.New

// deleteAccount asks for the name of the account, then deletes it with what it holds and returns its name as stored.
// ErrLastAdmin refuses the last admin before the name is typed, deleteuser being the real guard.
func deleteAccount(ctx context.Context, db bun.IDB, store silo.Store, name string) (string, error) {
	id, name, err := findAccount(ctx, db, name)
	if err != nil {
		return "", err
	}
	var only bool
	if err := db.NewRaw("SELECT admin AND (SELECT count(*) FROM users WHERE admin) <= 1 FROM users WHERE id = ?", id).Scan(ctx, &only); err != nil {
		return "", err
	}
	if only {
		return "", deleteuser.ErrLastAdmin
	}
	if err := typeName(name, "delete the account for good, with its notes, folders, tags, images, sessions, tokens and journal: nothing comes back"); err != nil {
		return "", err
	}

	process := deleteuser.Process(ctx, db, store, id)
	process.Run()
	return name, errOf(process)
}

// typeName asks to type the name of the account, as the app's danger zone and tide account purge do.
func typeName(name, what string) error {
	var typed string
	return huhform.New(
		huh.NewInput().Title(fmt.Sprintf("Type %s to %s", name, what)).Value(&typed).Validate(func(value string) error {
			if value != name {
				return errors.New("not the account's name")
			}
			return nil
		}),
	).Run()
}

// Settings prints the settings of the server, one key: value per line. With no row yet they are the defaults, said on
// stderr so stdout stays the settings.
func Settings(cobra *cobra.Command, args []string) error {
	ctx, db := cobra.Context(), postgrey.GetDb()
	stored, err := db.NewSelect().Model((*domain.ServerSettings)(nil)).Exists(ctx)
	if err != nil {
		return err
	}

	process := readserversettings.Process(ctx, db, nil)
	process.Run()
	if process.HasErr() {
		return process.GetErr()
	}
	printSettings(process.GetResult())
	if !stored {
		fmt.Fprintln(os.Stderr, "No settings stored yet: these are the defaults, the first serve stores its flags.")
	}
	return nil
}

// SettingsSet changes one setting, args[0] its key and args[1] its value; a running server applies it at once.
func SettingsSet(cobra *cobra.Command, args []string) error {
	input, err := editserversettings.ParseInput(args[0], args[1])
	if err != nil {
		return err
	}

	process := editserversettings.Process(cobra.Context(), postgrey.GetDb(), input)
	process.Run()
	if process.HasErr() {
		return process.GetErr()
	}
	printSettings(process.GetResult())
	fmt.Println("Successfully changed the setting: a running server applies it now")
	return nil
}

func printSettings(settings domain.ServerSettings) {
	fmt.Printf("mcp_enabled: %t\nweb_enabled: %t\nadd_user_mode: %s\ncli_token_lifetime: %s\ninactive_accounts: %s\n", settings.McpEnabled, settings.WebEnabled, settings.AddUserMode, settings.CLITokenLifetime, settings.InactiveAccounts)
}

// newPassword reads it from stdin with --password-stdin (scripts), else asks it twice.
func newPassword(cobra *cobra.Command) (string, error) {
	if fromStdin, _ := cobra.Flags().GetBool("password-stdin"); fromStdin {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && line == "" {
			return "", err
		}
		return strings.TrimRight(line, "\r\n"), nil
	}

	var password, again string
	err := huhform.New(passwordFields(&password, &again)...).Run()
	return password, err
}

// passwordFields asks a password twice.
func passwordFields(password, again *string) []huh.Field {
	return []huh.Field{
		huh.NewInput().Title("Password").EchoMode(huh.EchoModePassword).Value(password),
		huh.NewInput().Title("Password again").EchoMode(huh.EchoModePassword).Value(again).
			Validate(func(value string) error {
				if value != *password {
					return errors.New("the passwords differ")
				}
				return nil
			}),
	}
}

// Restart asks the running serve to restart a part of it, args[0] api or mcp, in the same process. The MCP comes back
// only while mcp_enabled is on.
func Restart(cobra *cobra.Command, args []string) error {
	part := map[string]string{"api": restartserver.API, "mcp": restartserver.MCP}[args[0]]
	process := restartserver.Process(cobra.Context(), postgrey.GetDb(), part)
	process.Run()
	if process.HasErr() {
		return process.GetErr()
	}
	fmt.Printf("Asked serve to restart the %s: nothing happens if serve is not running (%s-server status tells)\n", strings.ToUpper(args[0]), config.Current.Name)
	return nil
}

// Cleanup runs serve's hourly round now: index the notes left unindexed, purge what expired.
func Cleanup(cobra *cobra.Command, args []string) error {
	ctx := cobra.Context()
	store, err := silo.New(ctx)
	if err != nil {
		return err
	}
	if err := cmdserve.Cleanup(ctx, postgrey.GetDb(), store); err != nil {
		return err
	}
	fmt.Println("Successfully cleaned up")
	return nil
}

// Activity prints the journal of every account, or of args[0], the newest first, or as JSON with --json.
func Activity(cobra *cobra.Command, args []string) error {
	var asJSON bool
	if err := plumcliutilsargs.GetBoolFlags(cobra, map[string]*bool{"json": &asJSON}); err != nil {
		return err
	}
	input := listactivity.Input{}
	input.Period, _ = cobra.Flags().GetString("period")
	input.Kind, _ = cobra.Flags().GetString("kind")
	input.Limit, _ = cobra.Flags().GetInt("limit")
	if len(args) == 1 {
		input.Name = args[0]
	}

	process := listactivity.Process(cobra.Context(), postgrey.GetDb(), input)
	process.Run()
	if process.HasErr() {
		return process.GetErr()
	}
	if asJSON {
		plumdebug.Json(process.GetResult())
		return nil
	}
	if len(process.GetResult()) == 0 {
		fmt.Println("Nothing in this period")
		return nil
	}
	fmt.Print(style.Table(activityCells(process.GetResult(), "2006-01-02 15:04"), -1, 0))
	return nil
}

// activityCells are the entries under a header, their time in layout: what the command and the screen show.
func activityCells(rows []listactivity.Row, layout string) [][]string {
	cells := [][]string{{"When", "Account", "Action", "Title", "From"}}
	for _, row := range rows {
		cells = append(cells, []string{row.At.Local().Format(layout), row.Account, action(row), orDash(row.Title), row.Source})
	}
	return cells
}

// action is the kind, with how many notes a batch touched.
func action(row listactivity.Row) string {
	if row.Count > 0 {
		return fmt.Sprintf("%s (%s)", row.Kind, plural(int64(row.Count), "note"))
	}
	return row.Kind
}
