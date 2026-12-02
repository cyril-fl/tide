package cmdreadskill

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	plumcliconfig "github.com/cyril-fl/plum/cli/config"
	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	cmdcreateskill "github.com/cyril-fl/tide/v2/cli/cmd-create-skill"
	cmddeleteskill "github.com/cyril-fl/tide/v2/cli/cmd-delete-skill"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient/apitest"
	"github.com/cyril-fl/tide/v2/config"
	"github.com/spf13/cobra"
)

// add skill saves, then replaces keeping the description; show skill lists and prints one; remove skill deletes it,
// and a second time says it is gone; outside the Advanced plan each says so.
func TestSkills(t *testing.T) {
	ctx, tx := apitest.Serve(t)
	run := func(flags []plumcliconfig.Cmdflags, do func(*cobra.Command, []string) error, args []string, parse ...string) (string, error) {
		t.Helper()
		command := &cobra.Command{}
		plumcliutilsargs.Makeflags(command, flags)
		if err := command.ParseFlags(parse); err != nil {
			t.Fatal(err)
		}
		command.SetContext(ctx)
		return apitest.Stdout(t, func() error { return do(command, args) })
	}
	commands := config.Current.Commands.CLI

	if printed, err := run(commands.ReadSkill.Flags, Read, nil); err != nil || !strings.Contains(printed, "No skill") {
		t.Errorf("show none = %q, %v", printed, err)
	}
	if _, err := run(commands.CreateSkill.Flags, cmdcreateskill.Create, []string{"recipes"}, "--content", "# Draft"); err == nil {
		t.Error("add without description: want the server's refusal")
	}
	if _, err := run(commands.CreateSkill.Flags, cmdcreateskill.Create, []string{"recipes"}, "--content", "# Draft", "--description", "Format my recipes"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(commands.CreateSkill.Flags, cmdcreateskill.Create, []string{"recipes"}, "--content", "# Recipes"); err != nil {
		t.Fatal(err)
	}

	printed, err := run(commands.ReadSkill.Flags, Read, nil, "--json")
	var skills []apiclient.DomainSkill
	if err == nil {
		err = json.Unmarshal([]byte(printed), &skills)
	}
	if err != nil || len(skills) != 1 || skills[0].Content != "# Recipes" || skills[0].Description != "Format my recipes" {
		t.Errorf("show --json = %s, %v; want the replaced skill, its description kept", printed, err)
	}
	if printed, err := run(commands.ReadSkill.Flags, Read, []string{"recipes"}); err != nil || printed != "# Recipes\n" {
		t.Errorf("show recipes = %q, %v", printed, err)
	}

	if _, err := run(commands.DeleteSkill.Flags, cmddeleteskill.Delete, []string{"recipes"}); err != nil {
		t.Fatal(err)
	}
	if _, err := run(commands.DeleteSkill.Flags, cmddeleteskill.Delete, []string{"recipes"}); !errors.Is(err, apiclient.ErrNoSkill) {
		t.Errorf("second remove: err = %v, want ErrNoSkill", err)
	}

	apitest.Plan(t, ctx, tx, "pro")
	if _, err := run(commands.ReadSkill.Flags, Read, nil); !errors.Is(err, apiclient.ErrNoAdvanced) {
		t.Errorf("show on pro: err = %v, want ErrNoAdvanced", err)
	}
	if _, err := run(commands.CreateSkill.Flags, cmdcreateskill.Create, []string{"recipes"}, "--content", "x", "--description", "x"); !errors.Is(err, apiclient.ErrNoAdvanced) {
		t.Errorf("add on pro: err = %v, want ErrNoAdvanced", err)
	}
}
