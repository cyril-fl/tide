// Package forkmerge is what merge and rebase share: the two notes read, the merged text, the conflicts listed.
package forkmerge

import (
	"context"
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
func Read(ctx context.Context, client *apiclient.ClientWithResponses, id string) (Sides, error) {
	var s Sides
	origin, err := apiclient.Decode[apiclient.ReadforkResult](client.GetApiNotesIdFork(ctx, id))
	if err != nil {
		return s, err
	}
	s.Base = origin.Base
	if s.Fork, err = apiclient.Decode[apiclient.ReaditemResult](client.GetApiNotesId(ctx, id)); err != nil {
		return s, err
	}
	s.Origin, err = apiclient.Decode[apiclient.ReaditemResult](client.GetApiNotesId(ctx, origin.ForkOf))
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
	text, merged, err := Merge(cobra.Context(), client, s, kind)
	if err != nil || merged.Conflicts == 0 {
		return text, err
	}
	if asJSON, _ := cobra.Flags().GetBool("json"); asJSON {
		plumdebug.Json(merged)
	} else {
		fmt.Print(Conflicts(merged.Parts))
	}
	return "", fmt.Errorf("%d conflict(s), nothing written: resolve them and give the text with --content -", merged.Conflicts)
}

// Merge merges the fork (mine) and the original (theirs) through POST /api/merge: the merged text, or "" and the
// merge with its conflicts.
func Merge(ctx context.Context, client *apiclient.ClientWithResponses, s Sides, kind apiclient.CreatemergeBodyKind) (string, apiclient.CreatemergeMerged, error) {
	merged, err := apiclient.Decode[apiclient.CreatemergeMerged](client.PostApiMerge(ctx, apiclient.CreatemergeBody{
		Base: s.Base, Kind: kind, Mine: apiclient.Deref(s.Fork.Content), Theirs: apiclient.Deref(s.Origin.Content),
	}))
	if err != nil || merged.Conflicts > 0 {
		return "", merged, err
	}
	var lines []string
	for _, part := range merged.Parts {
		lines = append(lines, apiclient.Deref(part.Lines)...)
	}
	return strings.Join(lines, "\n"), merged, nil
}

// Conflicts lists each conflict with the lines of the fork and of the original.
func Conflicts(parts []apiclient.TextmergePart) string {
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
