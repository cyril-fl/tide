package cmdreadtag

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"charm.land/huh/v2"

	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	plumdebug "github.com/cyril-fl/plum/utils/debug"
	cmdedittag "github.com/cyril-fl/tide/cli/cmd-edit-tag"
	"github.com/cyril-fl/tide/cli/services/apiclient"
	"github.com/cyril-fl/tide/core/services/hashtag"
	"github.com/cyril-fl/tide/core/services/screen"
	"github.com/cyril-fl/tide/core/services/style"
	"github.com/spf13/cobra"
)

// page is the --limit and --offset of a tag's notes, 0 and 0 for all of them.
type page struct{ limit, offset int }

// tagPage is the tag and a page of its notes, with how many carry it in all.
type tagPage struct {
	apiclient.ReadtagResult
	Total int `json:"total"`
}

// Read shows one tag and its notes (as JSON with --json), or lists tags with --list, one value per line, or as
// YAML/JSON with --yaml/--json; --prefix and --min-notes keep some tags of --list and --similar, as the MCP's tags.
func Read(cobra *cobra.Command, args []string) error {
	var asList, similar, asYAML, asJSON bool
	if err := plumcliutilsargs.GetBoolFlags(cobra, map[string]*bool{"list": &asList, "similar": &similar, "yaml": &asYAML, "json": &asJSON}); err != nil {
		return err
	}
	flags := cobra.Flags()
	var filter apiclient.TagFilter
	var at page
	errs := make([]error, 4)
	filter.Prefix, errs[0] = flags.GetString("prefix")
	filter.MinNotes, errs[1] = flags.GetInt("min-notes")
	at.limit, errs[2] = flags.GetInt("limit")
	at.offset, errs[3] = flags.GetInt("offset")
	if err := errors.Join(errs...); err != nil {
		return err
	}
	if filter.MinNotes < 0 || at.limit < 0 || at.offset < 0 {
		return errors.New("--min-notes, --limit and --offset are 0 or more")
	}

	switch {
	case similar:
		return listSimilar(cobra, filter, asYAML, asJSON)
	case asList:
		return listTags(cobra, filter, asYAML, asJSON)
	case len(args) == 1 && asJSON:
		return printTag(cobra, args[0], at)
	case len(args) == 1:
		return showTag(cobra, args[0], at)
	default:
		return cobra.Help()
	}
}

// showTag shows the tag, then the path and uuid of each note carrying it; ctrl+e renames it.
func showTag(cobra *cobra.Command, value string, at page) error {
	client, err := apiclient.Read().Client()
	if err != nil {
		return err
	}
	for {
		output, err := loadTag(cobra.Context(), client, value, at)
		if err != nil {
			return err
		}

		edit, err := screen.Show(output)
		if err != nil || !edit {
			return err
		}
		// An aborted form goes back to the view unchanged; a rename reloads under the new value.
		if value, err = cmdedittag.Interactive(cobra.Context(), value); err != nil && !errors.Is(err, huh.ErrUserAborted) {
			return err
		}
	}
}

// printTag prints the tag, the notes carrying it and their total as JSON, for --json.
func printTag(cobra *cobra.Command, value string, at page) error {
	client, err := apiclient.Read().Client()
	if err != nil {
		return err
	}
	result, err := fetchTag(cobra.Context(), client, value, at)
	if err == nil {
		plumdebug.Json(result)
	}
	return err
}

func fetchTag(ctx context.Context, client *apiclient.ClientWithResponses, value string, at page) (tagPage, error) {
	result, total, err := apiclient.Paged[apiclient.ReadtagResult](client.GetApiTagsValue(ctx, value, &apiclient.GetApiTagsValueParams{Limit: &at.limit, Offset: &at.offset}))
	return tagPage{ReadtagResult: result, Total: total}, err
}

func loadTag(ctx context.Context, client *apiclient.ClientWithResponses, value string, at page) (string, error) {
	result, err := fetchTag(ctx, client, value, at)
	if err != nil {
		return "", err
	}

	header := style.Title().Render(result.Tag.Value) + "\n\n"
	if result.Total > len(result.Notes) {
		header += fmt.Sprintf("%d of %d notes\n\n", len(result.Notes), result.Total)
	}
	if len(result.Notes) == 0 {
		return header + style.Empty().Render("No note carries this tag"), nil
	}

	cells := make([][]string, len(result.Notes))
	for i, note := range result.Notes {
		cells[i] = []string{note.Path, note.Id}
	}
	return header + style.Table(cells, -1, 0), nil
}

func listTags(cobra *cobra.Command, filter apiclient.TagFilter, asYAML bool, asJSON bool) error {
	ctx := cobra.Context()
	client, err := apiclient.Read().Client()
	if err != nil {
		return err
	}
	tags, err := apiclient.Tags(ctx, client)
	if err != nil {
		return err
	}
	if filter != (apiclient.TagFilter{}) {
		// The counts only for --min-notes: a tag of no note is in GET /api/tags, not in the counts.
		counts := map[string]int{}
		if filter.MinNotes > 0 {
			graph, err := apiclient.Decode[[]apiclient.CounttagsTagCount](client.GetApiGraph(ctx))
			if err != nil {
				return err
			}
			for _, count := range graph {
				counts[strings.ToLower(count.Value)] = count.Notes
			}
		}
		tags = slices.DeleteFunc(tags, func(tag apiclient.DomainTag) bool {
			return !filter.Keeps(tag.Value, counts[strings.ToLower(tag.Value)])
		})
	}
	printTags(tags, asYAML, asJSON)
	return nil
}

// listSimilar prints the groups of close tags, one per line as "value (notes)" pairs, or as YAML/JSON.
func listSimilar(cobra *cobra.Command, filter apiclient.TagFilter, asYAML bool, asJSON bool) error {
	client, err := apiclient.Read().Client()
	if err != nil {
		return err
	}
	response, err := client.GetApiGraphWithResponse(cobra.Context())
	if err != nil {
		return err
	}
	if response.JSON200 == nil {
		return apiclient.Fail(response.HTTPResponse, response.Body)
	}
	counts := slices.DeleteFunc(*response.JSON200, func(count apiclient.CounttagsTagCount) bool { return !filter.Keeps(count.Value, count.Notes) })
	groups := hashtag.Similar(counts, func(c apiclient.CounttagsTagCount) string { return c.Value })
	switch {
	case asJSON:
		plumdebug.Json(groups)
	case asYAML:
		plumdebug.Yaml(groups)
	default:
		for _, group := range groups {
			pairs := make([]string, len(group))
			for i, tag := range group {
				pairs[i] = fmt.Sprintf("%s (%d)", tag.Value, tag.Notes)
			}
			fmt.Println(strings.Join(pairs, ", "))
		}
	}
	return nil
}

// printTags keeps the plain output to values only: ids are for scripts, through --yaml/--json.
func printTags(tags []apiclient.DomainTag, asYAML bool, asJSON bool) {
	switch {
	case asJSON:
		plumdebug.Json(tags)
	case asYAML:
		plumdebug.Yaml(tags)
	default:
		for _, tag := range tags {
			fmt.Println(tag.Value)
		}
	}
}
