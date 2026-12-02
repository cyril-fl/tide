package cmdreadduplicates

import (
	"context"
	"fmt"
	"time"

	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/cyril-fl/tide/v2/core/services/screen"
	"github.com/spf13/cobra"
)

// Read lists the groups of notes sharing a title anywhere, or a path with --same-path, through GET /api/duplicates.
func Read(cobra *cobra.Command, _ []string) error {
	var samePath, asJSON bool
	if err := plumcliutilsargs.GetBoolFlags(cobra, map[string]*bool{"same-path": &samePath, "json": &asJSON}); err != nil {
		return err
	}
	return printDuplicates(cobra.Context(), samePath, asJSON)
}

// printDuplicates prints the groups of notes sharing a title, or a path with samePath: the title or path, then each
// note's id, path, date and length.
func printDuplicates(ctx context.Context, samePath, asJSON bool) error {
	client, err := apiclient.Read().Client()
	if err != nil {
		return err
	}
	groups, err := apiclient.Duplicates(ctx, client, samePath)
	if err != nil {
		return err
	}
	if asJSON {
		screen.PrintJSON(groups)
		return nil
	}
	if len(groups) == 0 {
		fmt.Println("No duplicate")
	}
	for i, group := range groups {
		if i > 0 {
			fmt.Println()
		}
		fmt.Println(group.Key)
		for _, note := range group.Notes {
			updated, err := time.Parse(time.RFC3339Nano, note.UpdatedAt)
			if err != nil {
				return err
			}
			fmt.Printf("  %s  %s  %s  %d chars\n", note.Id, note.Path, updated.Format("2 Jan 2006"), note.Length)
		}
	}
	return nil
}
