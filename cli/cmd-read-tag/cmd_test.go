package cmdreadtag

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	plumcliutilsargs "github.com/cyril-fl/plum/cli/utils/args"
	plumdebug "github.com/cyril-fl/plum/utils/debug"
	"github.com/cyril-fl/tide/cli/services/apiclient"
	"github.com/cyril-fl/tide/cli/services/apiclient/apitest"
	"github.com/cyril-fl/tide/config"
	"github.com/cyril-fl/tide/core/domain"
	"github.com/cyril-fl/tide/core/services/process/createnote"
	"github.com/cyril-fl/tide/core/services/process/listtag"
	"github.com/cyril-fl/tide/core/services/process/readtag"
	"github.com/spf13/cobra"
)

// printKernel is printTags on the kernel's type: the generated one must print the same.
func printKernel(tags []domain.Tag, asYAML bool, asJSON bool) {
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

// The list through the API prints what listtag gives in the base, in each format, with no tag (an empty list, not
// null) and with some.
func TestListTags(t *testing.T) {
	ctx, tx := apitest.Serve(t)
	for _, tags := range [][]string{nil, {"go", "sql"}} {
		if tags != nil {
			note := createnote.Process(ctx, tx, createnote.Input{Content: "# Ideas", Tags: tags})
			note.Run()
			if note.HasErr() {
				t.Fatal(note.GetErr())
			}
		}
		process := listtag.Process(ctx, tx)
		process.Run()
		if process.HasErr() {
			t.Fatal(process.GetErr())
		}

		listed := process.GetResult()
		if listed == nil {
			listed = []domain.Tag{}
		}
		for _, format := range []struct{ yaml, json bool }{{}, {yaml: true}, {json: true}} {
			want, _ := apitest.Stdout(t, func() error { printKernel(listed, format.yaml, format.json); return nil })
			command := &cobra.Command{}
			command.SetContext(ctx)
			got, err := apitest.Stdout(t, func() error { return listTags(command, apiclient.TagFilter{}, format.yaml, format.json) })
			if err != nil || got != want {
				t.Errorf("%v %+v: printed %q, err = %v; want %q", tags, format, got, err, want)
			}
		}
	}
}

func TestLoadTag(t *testing.T) {
	ctx, tx := apitest.Serve(t)
	note := createnote.Process(ctx, tx, createnote.Input{Content: "# Ideas", Tags: []string{"go"}})
	note.Run()
	if note.HasErr() {
		t.Fatal(note.GetErr())
	}
	client, err := apiclient.Read().Client()
	if err != nil {
		t.Fatal(err)
	}

	output, err := loadTag(ctx, client, "go", page{})
	if err != nil || !strings.Contains(output, "/Ideas") || !strings.Contains(output, note.GetResult().ID) {
		t.Errorf("output %q, err = %v; want the note's path and uuid", output, err)
	}
	if _, err := loadTag(ctx, client, "nothing", page{}); err == nil || !strings.HasPrefix(err.Error(), readtag.ErrNotFound.Error()) {
		t.Errorf("unknown tag: err = %v, want %v", err, readtag.ErrNotFound)
	}

	command := &cobra.Command{}
	command.SetContext(ctx)
	printed, err := apitest.Stdout(t, func() error { return printTag(command, "go", page{}) })
	if err != nil || !strings.Contains(printed, `"value": "go"`) || !strings.Contains(printed, `"id": "`+note.GetResult().ID+`"`) {
		t.Errorf("--json: printed %s, err = %v; want the tag and its note", printed, err)
	}
}

// --similar prints each group of close tags on a line with the note counts; a tag alone is left out.
func TestListSimilar(t *testing.T) {
	ctx, tx := apitest.Serve(t)
	note := createnote.Process(ctx, tx, createnote.Input{Content: "# Ideas", Tags: []string{"Emploi", "Emploie", "go"}})
	note.Run()
	if note.HasErr() {
		t.Fatal(note.GetErr())
	}
	command := &cobra.Command{}
	command.SetContext(ctx)
	got, err := apitest.Stdout(t, func() error { return listSimilar(command, apiclient.TagFilter{}, false, false) })
	if err != nil || got != "Emploi (1), Emploie (1)\n" {
		t.Errorf("printed %q, err = %v", got, err)
	}
	got, err = apitest.Stdout(t, func() error { return listSimilar(command, apiclient.TagFilter{}, false, true) })
	if err != nil || !strings.Contains(got, `"value": "Emploie"`) {
		t.Errorf("JSON %q, err = %v", got, err)
	}
}

// --prefix and --min-notes keep some tags of the list and --similar, --limit and --offset page a tag's notes with
// their total, as the MCP's tags does.
func TestTagFilterAndPage(t *testing.T) {
	ctx, tx := apitest.Serve(t)
	for _, input := range []createnote.Input{{Content: "# A", Tags: []string{"cuisine", "go"}}, {Content: "# B", Tags: []string{"cuisine", "Cuisson", "Cuissons"}}} {
		note := createnote.Process(ctx, tx, input)
		note.Run()
		if note.HasErr() {
			t.Fatal(note.GetErr())
		}
	}
	command := &cobra.Command{}
	command.SetContext(ctx)
	for filter, want := range map[apiclient.TagFilter]string{
		{Prefix: "#CUI"}:               "cuisine\nCuisson\nCuissons\n",
		{MinNotes: 2}:                  "cuisine\n",
		{Prefix: "cuiss", MinNotes: 1}: "Cuisson\nCuissons\n",
	} {
		got, err := apitest.Stdout(t, func() error { return listTags(command, filter, false, false) })
		lines := strings.Split(strings.TrimSpace(got), "\n")
		slices.Sort(lines)
		wanted := strings.Split(strings.TrimSpace(want), "\n")
		slices.Sort(wanted)
		if err != nil || !slices.Equal(lines, wanted) {
			t.Errorf("list %+v = %q, err = %v; want %q", filter, got, err, want)
		}
	}
	// show tag without a tag lists them, the flags of the config read.
	shown := &cobra.Command{}
	plumcliutilsargs.Makeflags(shown, config.Current.Commands.CLI.ReadTag.Flags)
	shown.SetContext(ctx)
	if err := shown.ParseFlags([]string{"--min-notes", "2"}); err != nil {
		t.Fatal(err)
	}
	if got, err := apitest.Stdout(t, func() error { return Read(shown, nil) }); err != nil || got != "cuisine\n" {
		t.Errorf("show tag --min-notes 2 = %q, err = %v; want cuisine", got, err)
	}
	if got, err := apitest.Stdout(t, func() error { return listSimilar(command, apiclient.TagFilter{Prefix: "go"}, false, false) }); err != nil || got != "" {
		t.Errorf("--similar --prefix go = %q, err = %v; want no group", got, err)
	}

	client, err := apiclient.Read().Client()
	if err != nil {
		t.Fatal(err)
	}
	output, err := loadTag(ctx, client, "cuisine", page{limit: 1, offset: 1})
	if err != nil || !strings.Contains(output, "1 of 2 notes") || !strings.Contains(output, "/B") || strings.Contains(output, "/A") {
		t.Errorf("--limit 1 --offset 1 = %q, err = %v; want B alone, 1 of 2", output, err)
	}
	printed, err := apitest.Stdout(t, func() error { return printTag(command, "cuisine", page{limit: 1}) })
	if err != nil || !strings.Contains(printed, `"total": 2`) || !strings.Contains(printed, `"path": "/A"`) || strings.Contains(printed, `"path": "/B"`) {
		t.Errorf("--json --limit 1 = %s, err = %v; want A and total 2", printed, err)
	}
}
