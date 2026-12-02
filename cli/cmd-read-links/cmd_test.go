package cmdreadlinks

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient/apitest"
	"github.com/cyril-fl/tide/v2/core/services/process/createnote"
	"github.com/spf13/cobra"
)

// The broken links come through the API: [] and a message when there are none, then the table and --json
// once a note links to nowhere.
func TestRead(t *testing.T) {
	ctx, tx := apitest.Serve(t)
	read := func(asJSON bool) string {
		t.Helper()
		command := &cobra.Command{}
		command.Flags().Bool("json", asJSON, "")
		command.SetContext(ctx)
		printed, err := apitest.Stdout(t, func() error { return Read(command, nil) })
		if err != nil {
			t.Fatal(err)
		}
		return printed
	}

	if got := read(true); strings.TrimSpace(got) != "[]" {
		t.Errorf("--json without broken links = %q, want []", got)
	}
	if got := read(false); !strings.Contains(got, "No broken link") {
		t.Errorf("without broken links = %q", got)
	}

	note := createnote.Process(ctx, tx, createnote.Input{Content: "# Source\nsee [[Nowhere]]"})
	note.Run()
	if note.HasErr() {
		t.Fatal(note.GetErr())
	}

	var links []apiclient.ListbrokenlinksLink
	if err := json.Unmarshal([]byte(read(true)), &links); err != nil || len(links) != 1 || links[0].NotePath != "/Source" || links[0].Target != "Nowhere" || links[0].Kind != apiclient.Unresolved {
		t.Errorf("--json = %+v, err = %v", links, err)
	}
	if got := read(false); !strings.Contains(got, "/Source") || !strings.Contains(got, "Nowhere") || !strings.Contains(got, "unresolved") {
		t.Errorf("table = %q", got)
	}
}

// An account whose plan lacks brokenLinks gets the API's refusal.
func TestReadRefused(t *testing.T) {
	ctx, tx := apitest.Serve(t)
	apitest.Plan(t, ctx, tx, "base")
	command := &cobra.Command{}
	command.Flags().Bool("json", false, "")
	command.SetContext(ctx)
	if _, err := apitest.Stdout(t, func() error { return Read(command, nil) }); err == nil || !strings.Contains(err.Error(), "brokenLinks") {
		t.Errorf("err = %v, want the plan refusal", err)
	}
}

// With a note: its links and backlinks through the API, and [] rather than null for what it lacks.
func TestReadNote(t *testing.T) {
	ctx, tx := apitest.Serve(t)
	for _, content := range []string{"# Target", "# Source\nsee [[Target]]"} {
		note := createnote.Process(ctx, tx, createnote.Input{Content: content})
		if note.Run(); note.HasErr() {
			t.Fatal(note.GetErr())
		}
	}
	read := func(ref string, asJSON bool) string {
		t.Helper()
		command := &cobra.Command{}
		command.Flags().Bool("json", asJSON, "")
		command.SetContext(ctx)
		printed, err := apitest.Stdout(t, func() error { return Read(command, []string{ref}) })
		if err != nil {
			t.Fatal(err)
		}
		return printed
	}

	var links noteLinks
	printed := read("/Source", true)
	if err := json.Unmarshal([]byte(printed), &links); err != nil || len(links.Links) != 1 || links.Links[0].Path != "/Target" ||
		links.Backlinks == nil || len(links.Backlinks) != 0 || !strings.Contains(printed, `"neighbors": []`) {
		t.Errorf("/Source --json = %s, err = %v", printed, err)
	}
	if printed := read("/Target", false); !strings.Contains(printed, "Backlinks") || !strings.Contains(printed, "/Source") {
		t.Errorf("/Target = %q", printed)
	}
}
