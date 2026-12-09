package cmd

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cyril-fl/tide/v2/cli/services/apiclient"
	"github.com/cyril-fl/tide/v2/cli/services/apiclient/apitest"
	"github.com/cyril-fl/tide/v2/core/services/process/createfolder"
	"github.com/cyril-fl/tide/v2/core/services/process/createnote"
	"github.com/cyril-fl/tide/v2/core/services/process/forknote"
	"github.com/cyril-fl/tide/v2/core/services/process/mergefork"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var update = flag.Bool("update", false, "add the new fields of the --json outputs to testdata/json.golden")

const golden = "testdata/json.golden"

// TestJSONContract holds the --json outputs to their shape in testdata/json.golden, the contract of cli/CLAUDE.md:
// agents' skills pipe them into jq, so a field renamed or removed, a type changed or a list wrapped in an object
// fails, even with -update; a new field fails until -update adds it. Every command with --json needs a case.
func TestJSONContract(t *testing.T) {
	ctx, tx := apitest.Serve(t)
	folder := createfolder.Process(ctx, tx, createfolder.Input{Title: "Work"})
	folder.Run()
	if folder.HasErr() {
		t.Fatal(folder.GetErr())
	}
	notes := map[string]string{}
	for _, input := range []createnote.Input{
		{Content: "# Plan\nship it [[Other]] #go", ParentID: folder.GetResult().ID},
		{Content: "# Other\n[[Nowhere]] #go #Emploi #Emploie"},
		{Content: "# Dup"}, {Content: "# Dup"}, {Content: "# Gone"}, {Content: "# Branch"},
	} {
		note := createnote.Process(ctx, tx, input)
		note.Run()
		if note.HasErr() {
			t.Fatal(note.GetErr())
		}
		notes[string(note.GetResult().Title)] = note.GetResult().ID
	}
	client, err := apiclient.Read().Client()
	if err != nil {
		t.Fatal(err)
	}
	// A fork of Branch with a merge made, for show note and unmerge.
	forked := forknote.Process(ctx, tx, forknote.Input{ID: notes["Branch"], Content: "# Branch\n\none"})
	forked.Run()
	if forked.HasErr() {
		t.Fatal(forked.GetErr())
	}
	merged := mergefork.Process(ctx, tx, mergefork.Input{ID: forked.GetResult().ID, Content: "# Branch\n\none", Base: "# Branch\n\none"})
	merged.Run()
	if merged.HasErr() {
		t.Fatal(merged.GetErr())
	}
	ship, shipped := "ship", "shipped"
	if _, err := apiclient.Decode[apiclient.EditnotetextResult](client.PatchApiNotesIdText(ctx, notes["Plan"], apiclient.EditnotetextInput{Old: &ship, New: &shipped})); err != nil {
		t.Fatal(err)
	}
	versions, err := apiclient.Versions(ctx, client, notes["Plan"])
	if err != nil || len(versions) == 0 {
		t.Fatalf("versions = %v, %v; want the text before the edit", versions, err)
	}
	if _, err := apiclient.Decode[[]apiclient.DomainItem](client.DeleteApiNotesId(ctx, notes["Gone"])); err != nil {
		t.Fatal(err)
	}
	attachment := filepath.Join(t.TempDir(), "dot.gif")
	if err := os.WriteFile(attachment, []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;"), 0o600); err != nil {
		t.Fatal(err)
	}

	run := func(args ...string) (string, error) {
		defer resetFlags(cmdRoot)
		cmdRoot.SetArgs(args)
		return apitest.Stdout(t, func() error { return cmdRoot.ExecuteContext(ctx) })
	}
	for _, setup := range [][]string{{"add", "snippet", "Recipe", "--content", "# Recipe"}, {"add", "skill", "recipes", "--description", "Format my recipes", "--content", "# Recipes"}, {"add", "token", "script"}} {
		if out, err := run(setup...); err != nil {
			t.Fatalf("%v: %v, %s", setup, err, out)
		}
	}

	tokens, err := apiclient.Decode[[]apiclient.DomainAPIToken](client.GetApiMeTokens(ctx))
	if err != nil || len(tokens) != 1 {
		t.Fatalf("tokens = %v, %v; want the script one", tokens, err)
	}

	// Named cases: the golden file keys them by name, so an id in the args does not change the key.
	cases := []struct {
		name string
		args []string
	}{
		{"add file", []string{"add", "file", attachment}},
		{"add search", []string{"add", "search", "Cooking", "--tag", "go"}},
		{"edit search", []string{"edit", "search", "Cooking", "--name", "Cuisine"}},
		{"show note", []string{"show", "note", "/Work/Plan"}},
		{"show note several", []string{"show", "note", "/Work/Plan", "/Other", "--truncate", "3"}},
		{"show note --history", []string{"show", "note", "/Work/Plan", "--history"}},
		{"show note --version", []string{"show", "note", "/Work/Plan", "--version", versions[0].Id}},
		{"show note fork", []string{"show", "note", forked.GetResult().ID}},
		{"show folder", []string{"show", "folder"}},
		{"show folder page", []string{"show", "folder", "/Work", "--tags", "--length", "--preview", "3", "--limit", "1"}},
		{"show links", []string{"show", "links"}},
		{"show links note", []string{"show", "links", "/Work/Plan"}},
		{"show tag", []string{"show", "tag", "go"}},
		{"show tag list", []string{"show", "tag"}},
		{"show tag --similar", []string{"show", "tag", "--similar"}},
		{"show file", []string{"show", "file"}},
		{"show snippet", []string{"show", "snippet"}},
		{"show snippet name", []string{"show", "snippet", "Recipe"}},
		{"add snippet", []string{"add", "snippet", "Draft", "--content", "# Draft"}},
		{"remove snippet", []string{"remove", "snippet", "Draft"}},
		{"show skill", []string{"show", "skill"}},
		{"show skill name", []string{"show", "skill", "recipes"}},
		{"add skill", []string{"add", "skill", "draft", "--description", "A draft", "--content", "# Draft"}},
		{"remove skill", []string{"remove", "skill", "draft"}},
		{"show search", []string{"show", "search"}},
		{"show search name", []string{"show", "search", "Cuisine"}},
		{"show token", []string{"show", "token"}},
		{"trash", []string{"trash"}},
		{"replace", []string{"replace", "shipped", "done", "--dry-run"}},
		{"search", []string{"search", "go"}},
		{"show duplicates", []string{"show", "duplicates"}},
		{"tag notes", []string{"tag", "notes", "/Other", "--add", "x", "--dry-run"}},
		{"recent", []string{"recent"}},
		{"whoami", []string{"whoami"}},
		// The writes, in an order where each finds what it needs: --json prints what the API answered.
		{"add note", []string{"add", "note", "--content", "# Scratch", "--parent", "/Work", "--pin"}},
		{"pinned", []string{"pinned"}}, // after a pinned note, so its rows have their shape
		{"add folder", []string{"add", "folder", "--title", "Box"}},
		{"add tag", []string{"add", "tag", "fresh"}},
		{"add token", []string{"add", "token", "json"}},
		{"edit note", []string{"edit", "note", "/Work/Scratch", "--title", "Scratched"}},
		{"edit folder", []string{"edit", "folder", "/Box", "--title", "Crate"}},
		{"edit tag", []string{"edit", "tag", "fresh", "fresher"}},
		{"move", []string{"move", "/Work/Scratched", "--parent", "/Crate"}},
		{"fork", []string{"fork", "/Work/Plan"}},
		{"unmerge", []string{"unmerge", forked.GetResult().ID}},
		{"rebase", []string{"rebase", forked.GetResult().ID}},
		{"merge", []string{"merge", forked.GetResult().ID, "--keep"}},
		{"remove note", []string{"remove", "note", "/Crate/Scratched"}},
		{"restore", []string{"restore", notes["Gone"]}},
		{"remove folder", []string{"remove", "folder", "/Crate"}},
		{"remove tag", []string{"remove", "tag", "fresher", "--dry-run"}},
		{"remove search", []string{"remove", "search", "Cuisine"}},
		{"remove token", []string{"remove", "token", tokens[0].Id}},
		{"trash empty", []string{"trash", "empty", "--yes"}}, // last: it deletes what the cases above trashed
	}

	// Every command with --json has a case.
	var commands []*cobra.Command
	var walk func(*cobra.Command)
	walk = func(command *cobra.Command) {
		if command.Flags().Lookup("json") != nil {
			commands = append(commands, command)
		}
		for _, child := range command.Commands() {
			walk(child)
		}
	}
	walk(cmdRoot)
	for _, command := range commands {
		words := strings.Fields(strings.TrimPrefix(command.CommandPath(), cmdRoot.Name()+" "))
		if !slices.ContainsFunc(cases, func(c struct {
			name string
			args []string
		}) bool {
			return len(c.args) >= len(words) && slices.Equal(c.args[:len(words)], words)
		}) {
			t.Errorf("%q takes --json but has no case in TestJSONContract", command.CommandPath())
		}
	}

	want := map[string]map[string]string{}
	if data, err := os.ReadFile(golden); err == nil {
		if err := json.Unmarshal(data, &want); err != nil {
			t.Fatal(err)
		}
	}
	got := map[string]map[string]string{}
	for _, c := range cases {
		out, err := run(append(c.args, "--json")...)
		var value any
		if err == nil {
			err = json.Unmarshal([]byte(out), &value)
		}
		if err != nil {
			t.Errorf("%s: %v, printed %q", c.name, err, out)
			continue
		}
		got[c.name] = map[string]string{}
		shape(value, "$", got[c.name])
	}

	broken, added := false, false
	for name, fields := range want {
		if _, ran := got[name]; !ran {
			t.Errorf("%s: in %s but no longer a case; restore it", name, golden)
			broken = true
			continue
		}
		for path, kind := range fields {
			now, ok := got[name][path]
			if !ok || now != kind && now != "null" && kind != "null" {
				t.Errorf("%s: %s was %s, now %q: the --json shape is a contract (cli/CLAUDE.md), add a field instead", name, path, kind, now)
				broken = true
			}
		}
	}
	for name, fields := range got {
		for path, kind := range fields {
			if old, ok := want[name][path]; !ok || old == "null" && kind != "null" {
				added = true
				if want[name] == nil {
					want[name] = map[string]string{}
				}
				want[name][path] = kind
				if !*update {
					t.Errorf("%s: new %s %s, run go test ./cmd -run JSONContract -update to add it to %s", name, kind, path, golden)
				}
			}
		}
	}
	if *update && added && !broken {
		data, err := json.MarshalIndent(want, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, append(data, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// shape records the type of every field of value under its path, an array's elements under path[] merged; a null
// gives way to a type another element has.
func shape(value any, path string, into map[string]string) {
	kind := "null"
	switch v := value.(type) {
	case map[string]any:
		kind = "object"
		for key, child := range v {
			shape(child, path+"."+key, into)
		}
	case []any:
		kind = "array"
		for _, child := range v {
			shape(child, path+"[]", into)
		}
	case string:
		kind = "string"
	case float64:
		kind = "number"
	case bool:
		kind = "bool"
	}
	if into[path] == "" || into[path] == "null" {
		into[path] = kind
	}
}

// resetFlags puts every flag back to its default between two runs of the same command tree.
func resetFlags(command *cobra.Command) {
	command.Flags().VisitAll(func(f *pflag.Flag) {
		if slice, ok := f.Value.(pflag.SliceValue); ok {
			slice.Replace(nil)
		} else {
			f.Value.Set(f.DefValue)
		}
		f.Changed = false
	})
	for _, child := range command.Commands() {
		resetFlags(child)
	}
}
