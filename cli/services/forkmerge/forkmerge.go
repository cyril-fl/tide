// Package forkmerge is what merge and rebase share: the two notes read, the merged text, the conflicts listed.
package forkmerge

import (
	"fmt"
	"strings"

	plumdebug "github.com/cyril-fl/plum/utils/debug"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/spf13/cobra"
)

// Sides is a fork and its original as read, and the original's text the fork was made from.
type Sides struct {
	Fork, Origin apiclient.ReaditemResult
	Base         string
}

// Read reads a fork, its origin (GET /api/notes/{id}/fork) and its original.
func Read(cobra *cobra.Command, client *apiclient.ClientWithResponses, id string) (Sides, error) {
	var s Sides
	origin, err := apiclient.Decode[apiclient.ReadforkResult](client.GetApiNotesIdFork(cobra.Context(), id))
	if err != nil {
		return s, err
	}
	s.Base = origin.Base
	if s.Fork, err = apiclient.Decode[apiclient.ReaditemResult](client.GetApiNotesId(cobra.Context(), id)); err != nil {
		return s, err
	}
	s.Origin, err = apiclient.Decode[apiclient.ReaditemResult](client.GetApiNotesId(cobra.Context(), origin.ForkOf))
	return s, err
}

// Version is updated_at of a note, or its created_at when never saved since: what the API's 409 compares.
func Version(item apiclient.DomainItem) *string {
	if item.UpdatedAt != nil {
		return item.UpdatedAt
	}
	return &item.CreatedAt
}

// Text is the text to save: the --content given, as is, or the merge of the fork (mine) and the original (theirs)
// through POST /api/merge. Conflicts write nothing: they are listed (--json prints the parts) and Text fails.
func Text(cobra *cobra.Command, client *apiclient.ClientWithResponses, s Sides, kind apiclient.CreatemergeBodyKind) (string, error) {
	if cobra.Flags().Changed("content") {
		return cobra.Flags().GetString("content")
	}
	merged, err := apiclient.Decode[apiclient.CreatemergeMerged](client.PostApiMerge(cobra.Context(), apiclient.CreatemergeBody{
		Base: s.Base, Kind: kind, Mine: apiclient.Deref(s.Fork.Content), Theirs: apiclient.Deref(s.Origin.Content),
	}))
	if err != nil {
		return "", err
	}
	if merged.Conflicts > 0 {
		if asJSON, _ := cobra.Flags().GetBool("json"); asJSON {
			plumdebug.Json(merged)
		} else {
			fmt.Print(conflicts(merged.Parts))
		}
		return "", fmt.Errorf("%d conflict(s), nothing written: resolve them and give the text with --content -", merged.Conflicts)
	}
	var lines []string
	for _, part := range merged.Parts {
		lines = append(lines, apiclient.Deref(part.Lines)...)
	}
	return strings.Join(lines, "\n"), nil
}

// conflicts lists each conflict with the lines of the fork and of the original.
func conflicts(parts []apiclient.TextmergePart) string {
	var out strings.Builder
	n := 0
	for _, part := range parts {
		if part.Lines != nil {
			continue
		}
		n++
		fmt.Fprintf(&out, "Conflict %d\n  fork:\n", n)
		for _, line := range apiclient.Deref(part.Mine) {
			fmt.Fprintf(&out, "    %s\n", line)
		}
		out.WriteString("  original:\n")
		for _, line := range apiclient.Deref(part.Theirs) {
			fmt.Fprintf(&out, "    %s\n", line)
		}
	}
	return out.String()
}
