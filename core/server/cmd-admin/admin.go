package cmdadmin

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"github.com/cyril-fl/tide/v2/config"
	cmdserve "github.com/cyril-fl/tide/v2/core/server/cmd-serve"
	"github.com/cyril-fl/tide/v2/core/services/huhform"
	"github.com/cyril-fl/tide/v2/core/services/postgrey"
	"github.com/cyril-fl/tide/v2/core/services/process/adduser"
	"github.com/cyril-fl/tide/v2/core/services/process/resetpassword"
	"github.com/cyril-fl/tide/v2/core/services/process/rotatesecret"
	"github.com/cyril-fl/tide/v2/core/services/silo"
	"github.com/spf13/cobra"
	"github.com/uptrace/bun"
	"golang.org/x/term"
)

// Admin opens the admin's screen: the server's state, the accounts and the settings, on the base like the other
// admin commands. It needs a terminal.
func Admin(cobra *cobra.Command, args []string) error {
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return errors.New("admin needs a terminal: with docker or podman, exec it with -it")
	}
	db := postgrey.GetDb()
	clean := func(ctx context.Context) error {
		store, err := silo.New(ctx)
		if err != nil {
			return err
		}
		return cmdserve.Cleanup(ctx, db, store)
	}
	return loop(newModel(cobra.Context(), db, silo.New, clean))
}

// loop runs the screen again after each form: a form takes the terminal, the screen keeps its state in between.
func loop(m *model) error {
	for {
		if _, err := tea.NewProgram(m).Run(); err != nil {
			return err
		}
		action := m.action
		if action.kind == formNone {
			return nil
		}
		m.action = formAction{}
		m.finish(m.runForm(action))
	}
}

// runForm asks what the action needs, then does it. It returns what was done; a new account gets the cursor.
func (m *model) runForm(action formAction) (string, error) {
	switch action.kind {
	case formAddUser:
		name, err := addUserForm(m.ctx, m.db)
		if err == nil {
			m.focus = name
		}
		return "Created account " + name, err
	case formResetPassword:
		return resetPasswordForm(m.ctx, m.db, action.name)
	case formPurgeUser:
		name, err := purgeAccount(m.ctx, m.db, action.name)
		return "Emptied account " + name, err
	case formDeleteUser:
		store, err := m.connect(m.ctx)
		if err != nil {
			return "", err
		}
		name, err := deleteAccount(m.ctx, m.db, store, action.name)
		return "Deleted account " + name, err
	}
	return rotateSecretForm(m.ctx, m.db)
}

// addUserForm creates the account the form describes and returns its name.
func addUserForm(ctx context.Context, db bun.IDB) (string, error) {
	var name, password, again string
	fields := append([]huh.Field{huh.NewInput().Title("Name").Value(&name)}, passwordFields(&password, &again)...)
	if err := huhform.New(fields...).Run(); err != nil {
		return "", err
	}
	add := adduser.Process(ctx, db, adduser.Input{Name: name, Password: password})
	add.Run()
	if add.HasErr() {
		return "", add.GetErr()
	}
	return add.GetResult().Name, nil
}

func resetPasswordForm(ctx context.Context, db bun.IDB, name string) (string, error) {
	var password, again string
	if err := huhform.New(passwordFields(&password, &again)...).Run(); err != nil {
		return "", err
	}
	reset := resetpassword.Process(ctx, db, name, password)
	reset.Run()
	if reset.HasErr() {
		return "", reset.GetErr()
	}
	return "Reset the password of " + name + ": log in again on every device", nil
}

// rotateSecretForm seals the keys of the accounts by the secret the server runs with, in place of the old one given,
// once "rotate" is typed: the keys of every account are rewritten.
func rotateSecretForm(ctx context.Context, db bun.IDB) (string, error) {
	var old, confirm string
	err := huhform.New(
		huh.NewInput().Title("Old "+config.Env("SECRET")).EchoMode(huh.EchoModePassword).Value(&old),
		huh.NewInput().Title("Type rotate to confirm").Value(&confirm).Validate(func(value string) error {
			if strings.TrimSpace(value) != "rotate" {
				return errors.New("type rotate to confirm")
			}
			return nil
		}),
	).Run()
	if err != nil {
		return "", err
	}
	rotate := rotatesecret.Process(ctx, db, old)
	rotate.Run()
	if rotate.HasErr() {
		return "", rotate.GetErr()
	}
	return fmt.Sprintf("Sealed %d account keys by the current %s: keep it in the server's environment", rotate.GetResult(), config.Env("SECRET")), nil
}
