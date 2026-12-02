package cmdreadskill

import (
	"fmt"
	"slices"

	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	plumdebug "github.com/cyril-fl/plum/utils/debug"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/cyril-fl/tide/v2/core/services/style"
	"github.com/spf13/cobra"
)

// Read lists the agent skills of the account with their description, or prints the markdown of the one named.
func Read(cobra *cobra.Command, args []string) error {
	var asJSON bool
	if err := plumcliutilsargs.GetBoolFlags(cobra, map[string]*bool{"json": &asJSON}); err != nil {
		return err
	}
	client, err := apiclient.Read().Client()
	if err != nil {
		return err
	}
	skills, err := apiclient.Skills(cobra.Context(), client)
	if err != nil {
		return err
	}

	if len(args) == 1 {
		i := slices.IndexFunc(skills, func(s apiclient.DomainSkill) bool { return s.Name == args[0] })
		switch {
		case i < 0:
			return fmt.Errorf("%w: %q", apiclient.ErrNoSkill, args[0])
		case asJSON:
			plumdebug.Json(skills[i])
		default:
			fmt.Println(skills[i].Content)
		}
		return nil
	}

	switch {
	case asJSON:
		plumdebug.Json(skills)
	case len(skills) == 0:
		fmt.Println(style.Empty().Render("No skill"))
	default:
		cells := [][]string{{"Name", "Description"}}
		for _, skill := range skills {
			cells = append(cells, []string{skill.Name, skill.Description})
		}
		fmt.Print(style.Table(cells, -1, 0))
	}
	return nil
}
