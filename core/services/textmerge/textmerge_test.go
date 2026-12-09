package textmerge

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

const base = "# Courses\n\n- Pain\n- Lait\n- Œufs"

// conflict is a conflict part as merge.test.ts writes it, without its rows.
type conflict struct{ mine, theirs []string }

func TestMerge(t *testing.T) {
	fork := "# Courses (version du 1 nov.)\n\n- Pain\n- Lait\n- Œufs"
	code := "```\n# not a title\n```\none"
	copied := strings.Replace(base, "# Courses", "# Copie", 1)
	cases := []struct {
		name               string
		merge              func(base, mine, theirs string) []Part
		base, mine, theirs string
		conflicts          []conflict
		texts              map[string]string // the text with every conflict resolved by the same choice
	}{
		// From web/test/merge.test.ts.
		{"changes in different places merge on their own", Merge, base,
			"# Courses\n\n- Pain complet\n- Lait\n- Œufs", "# Courses\n\n- Pain\n- Lait\n- Œufs\n- Riz",
			nil, map[string]string{"both": "# Courses\n\n- Pain complet\n- Lait\n- Œufs\n- Riz"}},
		{"the same line changed on both sides is a conflict", Merge, base,
			strings.Replace(base, "Lait", "Lait demi-écrémé", 1), strings.Replace(base, "Lait", "Lait d'avoine", 1),
			[]conflict{{[]string{"- Lait demi-écrémé"}, []string{"- Lait d'avoine"}}}, map[string]string{
				"mine":   strings.Replace(base, "Lait", "Lait demi-écrémé", 1),
				"theirs": strings.Replace(base, "Lait", "Lait d'avoine", 1),
				"both":   strings.Replace(base, "- Lait", "- Lait demi-écrémé\n\n- Lait d'avoine", 1),
			}},
		{"a fork merges back without its title", MergeFork, fork,
			strings.Replace(fork, "- Œufs", "- Œufs\n- Riz", 1), strings.Replace(base, "# Courses", "## Liste", 1),
			nil, map[string]string{"both": "## Liste\n\n- Pain\n- Lait\n- Œufs\n- Riz"}},
		{"a fork merges into an original with no title, a heading in code being none", MergeFork, "# Copie\n\n" + code,
			"# Copie\n\n" + code + "\ntwo", code,
			nil, map[string]string{"both": code + "\ntwo"}},
		{"a fork whose title was deleted keeps its next heading (#176)", MergeFork, "# Copie\n\n## Section\ntexte",
			"## Section\ntexte\nplus", "# Courses\n\n## Section\ntexte",
			nil, map[string]string{"both": "# Courses\n## Section\ntexte\nplus"}},
		{"a conflict of a fork shows no title line", MergeFork, "# Copie\n\n- Pain",
			"# Copie renommée\n\n- Pain complet", "# Courses\n\n- Pain blanc",
			[]conflict{{[]string{"- Pain complet"}, []string{"- Pain blanc"}}}, map[string]string{"mine": "# Courses\n\n- Pain complet"}},
		{"both sides of a fork adding a title keep it once", MergeFork, "b", "a\n# T\nc", "z\n# T\ny",
			[]conflict{{[]string{"a", "# T", "c"}, []string{"z", "# T", "y"}}}, map[string]string{"both": "a\n\nz\n# T\nc\n\ny"}},
		{"a fork rebases on its original keeping its own title", RebaseFork, copied,
			strings.Replace(copied, "- Pain", "- Pain complet", 1), base + "\n- Riz",
			nil, map[string]string{"both": "# Copie\n\n- Pain complet\n- Lait\n- Œufs\n- Riz"}},
		{"a conflict of a rebase shows the fork as mine", RebaseFork, copied,
			strings.Replace(copied, "Lait", "Lait copie", 1), strings.Replace(base, "Lait", "Lait origine", 1),
			[]conflict{{[]string{"- Lait copie"}, []string{"- Lait origine"}}}, map[string]string{"mine": strings.Replace(copied, "Lait", "Lait copie", 1)}},
		// Edges, their expectations given by merge.ts.
		{"empty texts", Merge, "", "", "", nil, map[string]string{"both": ""}},
		{"empty base, both sides written", Merge, "", "a", "b", []conflict{{[]string{"a"}, []string{"b"}}}, nil},
		{"trailing newline, changes touching", Merge, "a\nb\n", "a\nB\n", "a\nb\nc\n",
			[]conflict{{[]string{"B"}, []string{"b", "c"}}}, map[string]string{"theirs": "a\nb\nc\n"}},
		{"conflict at the start", Merge, "a\nb\nc", "A\nb\nc", "Z\nb\nc",
			[]conflict{{[]string{"A"}, []string{"Z"}}}, map[string]string{"mine": "A\nb\nc"}},
		{"conflict at the end", Merge, "a\nb\nc", "a\nb\nC", "a\nb\nZ",
			[]conflict{{[]string{"C"}, []string{"Z"}}}, map[string]string{"theirs": "a\nb\nZ"}},
		{"a title moved in the fork", MergeFork, "intro\n# Copie\ntexte", "# Copie\nintro\ntexte plus", "intro\n# Courses\ntexte",
			nil, map[string]string{"both": "# Courses\nintro\ntexte plus"}},
		{"the original's title deleted, a rebase keeps the fork's", RebaseFork, "# Copie\ntexte", "# Copie\ntexte\nplus", "texte\nautre",
			[]conflict{{[]string{"plus"}, []string{"autre"}}}, map[string]string{"mine": "# Copie\ntexte\nplus"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			parts := c.merge(c.base, c.mine, c.theirs)
			var conflicts []conflict
			for _, part := range parts {
				if part.Conflict() {
					conflicts = append(conflicts, conflict{part.Mine, part.Theirs})
					if !reflect.DeepEqual(part.Rows, Rows(part.Mine, part.Theirs)) {
						t.Errorf("rows = %v", part.Rows)
					}
				}
			}
			if !reflect.DeepEqual(conflicts, c.conflicts) {
				t.Errorf("conflicts = %q, want %q", conflicts, c.conflicts)
			}
			for choice, want := range c.texts {
				if got := text(parts, choice); got != want {
					t.Errorf("%s: %q, want %q", choice, got, want)
				}
			}
		})
	}
}

func TestRows(t *testing.T) {
	cases := []struct {
		name         string
		mine, theirs []string
		want         []Row
	}{
		{"a conflict compared line by line", []string{"a", "B", "c"}, []string{"a", "b", "c", "d"}, []Row{
			{Same, "a"}, {Removed, "b"}, {Added, "B"}, {Same, "c"}, {Removed, "d"},
		}},
		{"a side emptied", []string{}, []string{"x"}, []Row{{Removed, "x"}}},
		{"both empty", []string{}, []string{}, []Row{}},
	}
	for _, c := range cases {
		if got := Rows(c.mine, c.theirs); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestChanges(t *testing.T) {
	cases := []struct {
		name          string
		before, after string
		want          []Change
	}{
		{"lines removed and added", "a\nb\nc", "a\nB\nc\nd", []Change{
			{Same, []string{"a"}}, {Removed, []string{"b"}}, {Added, []string{"B"}}, {Same, []string{"c"}}, {Added, []string{"d"}},
		}},
		{"empty texts", "", "", []Change{{Same, []string{""}}}},
		{"emptied", "a", "", []Change{{Removed, []string{"a"}}, {Added, []string{""}}}},
	}
	for _, c := range cases {
		if got := Changes(c.before, c.after); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestPartJSON(t *testing.T) {
	got, err := json.Marshal([]Part{{Lines: []string{}}, {Mine: []string{}, Theirs: []string{"x"}, Rows: Rows([]string{}, []string{"x"})}})
	if err != nil {
		t.Fatal(err)
	}
	if want := `[{"lines":[]},{"mine":[],"theirs":["x"],"rows":[{"kind":"removed","line":"x"}]}]`; string(got) != want {
		t.Errorf("%s, want %s", got, want)
	}
}

// Past the edits the forward walk takes, the middle snake splits the diff: still a longest common subsequence.
func TestLongDiff(t *testing.T) {
	a, b := make([]string, 3000), make([]string, 2500)
	for i := range a {
		a[i] = fmt.Sprint(i % 7)
	}
	for i := range b {
		b[i] = fmt.Sprint(i % 5)
	}
	pairs := lcs(a, b)
	for i, p := range pairs {
		if a[p[0]] != b[p[1]] || i > 0 && (p[0] <= pairs[i-1][0] || p[1] <= pairs[i-1][1]) {
			t.Fatalf("pair %d %v is not a common line in order", i, p)
		}
	}
	if want := lcsLength(a, b); len(pairs) != want {
		t.Errorf("%d lines in common, want %d", len(pairs), want)
	}
}

// Helpers

// lcsLength is the textbook dynamic program, two rows at a time.
func lcsLength(a, b []string) int {
	prev, row := make([]int, len(b)+1), make([]int, len(b)+1)
	for i := range a {
		for j := range b {
			if a[i] == b[j] {
				row[j+1] = prev[j] + 1
			} else {
				row[j+1] = max(row[j], prev[j+1])
			}
		}
		prev, row = row, prev
	}
	return prev[len(b)]
}

// text is mergedText of merge.ts, each conflict resolved by choice as pickedLines(rows, choose(rows, choice)) does:
// in a changed block this side's lines first, a blank line between the two sides.
func text(parts []Part, choice string) string {
	var out []string
	for _, part := range parts {
		if !part.Conflict() {
			out = append(out, part.Lines...)
			continue
		}
		var mine, theirs []string
		flush := func() {
			out = append(out, mine...)
			if len(mine) > 0 && len(theirs) > 0 {
				out = append(out, "")
			}
			out = append(out, theirs...)
			mine, theirs = nil, nil
		}
		for _, row := range part.Rows {
			switch {
			case row.Kind == Same:
				flush()
				out = append(out, row.Line)
			case row.Kind == Added && choice != "theirs":
				mine = append(mine, row.Line)
			case row.Kind == Removed && choice != "mine":
				theirs = append(theirs, row.Line)
			}
		}
		flush()
	}
	return strings.Join(out, "\n")
}
