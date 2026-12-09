// Package textmerge merges and compares texts by lines, as web/app/utils/merge.ts does with node-diff3: a three-way
// merge (#78), the merge and rebase of a fork that keep each note's title, and the line changes of a version.
package textmerge

import (
	"errors"
	"slices"
	"sort"
	"strings"

	"github.com/cyril-fl/tide/v2/core/services/notetitle"
)

// The kinds of a Row or a Change: a line in both, only in the other side (theirs, before), only in this one.
const (
	Same    = "same"
	Removed = "removed"
	Added   = "added"
)

// Part is lines both sides agree on, or a conflict: lines changed on both sides in the same place, with its Rows.
// Lines is nil for a conflict only, so the JSON holds lines or mine, theirs and rows, an empty side as [].
type Part struct {
	Lines  []string `json:"lines,omitzero" binding:"optional"`
	Mine   []string `json:"mine,omitzero" binding:"optional"`
	Theirs []string `json:"theirs,omitzero" binding:"optional"`
	Rows   []Row    `json:"rows,omitzero" binding:"optional"`
}

// Conflict tells a conflict from lines agreed on.
func (p Part) Conflict() bool { return p.Lines == nil }

// Row is a line of a conflict compared from the other side (theirs) to this one (mine).
type Row struct {
	Kind string `json:"kind" enums:"same,removed,added"`
	Line string `json:"line"`
}

// Change is a block of lines kept, removed or added from before to after.
type Change struct {
	Kind  string   `json:"kind" enums:"same,removed,added"`
	Lines []string `json:"lines"`
}

// ErrInvalidKind is a merge named neither plain, fork nor rebase.
var ErrInvalidKind = errors.New("invalid merge kind: plain, fork or rebase")

// Kind gives the merge the API names kind: plain is Merge, fork MergeFork, rebase RebaseFork.
func Kind(kind string) (func(base, mine, theirs string) []Part, error) {
	if merge, ok := map[string]func(base, mine, theirs string) []Part{"plain": Merge, "fork": MergeFork, "rebase": RebaseFork}[kind]; ok {
		return merge, nil
	}
	return nil, ErrInvalidKind
}

// Merge is the three-way merge of mine and theirs, both changed from base: a change on one side passes, the same change
// on both too, different changes in the same place are a conflict. diff3Merge(mine, base, theirs) of node-diff3.
func Merge(base, mine, theirs string) []Part {
	return withRows(merge(lines(base), lines(mine), lines(theirs)))
}

// MergeFork merges a fork (mine) back into its original (theirs): the fork's title line is left out, the fork being
// retitled, and the original keeps its own, where it is.
func MergeFork(base, mine, theirs string) []Part {
	return withRows(mergeFork(base, mine, theirs))
}

// RebaseFork brings into a fork (mine) what changed in its original (theirs) since base, the fork keeping its title:
// MergeFork the other way round, each conflict turned back so mine stays the fork.
func RebaseFork(base, mine, theirs string) []Part {
	parts := mergeFork(base, theirs, mine)
	for i, part := range parts {
		parts[i].Mine, parts[i].Theirs = part.Theirs, part.Mine
	}
	return withRows(parts)
}

// Rows gives the lines of a conflict in order, from the other side (theirs) to this one (mine).
func Rows(mine, theirs []string) []Row {
	rows := []Row{}
	for _, s := range spans(theirs, mine) {
		if s.same {
			rows = appendRows(rows, Same, theirs[s.a0:s.a1])
			continue
		}
		rows = appendRows(rows, Removed, theirs[s.a0:s.a1])
		rows = appendRows(rows, Added, mine[s.b0:s.b1])
	}
	return rows
}

// Changes gives the lines kept, removed and added from before to after, for the comparison of a version; no empty block.
func Changes(before, after string) []Change {
	a, b := lines(before), lines(after)
	changes := []Change{}
	for _, s := range spans(a, b) {
		if s.same {
			changes = append(changes, Change{Same, a[s.a0:s.a1]})
			continue
		}
		if s.a1 > s.a0 {
			changes = append(changes, Change{Removed, a[s.a0:s.a1]})
		}
		if s.b1 > s.b0 {
			changes = append(changes, Change{Added, b[s.b0:s.b1]})
		}
	}
	return changes
}

// Helpers

func lines(text string) []string { return strings.Split(text, "\n") }

func appendRows(rows []Row, kind string, lines []string) []Row {
	for _, line := range lines {
		rows = append(rows, Row{kind, line})
	}
	return rows
}

func withRows(parts []Part) []Part {
	for i, part := range parts {
		if part.Conflict() {
			parts[i].Rows = Rows(part.Mine, part.Theirs)
		}
	}
	return parts
}

// hunk is a block of base, o[o0:o1], that side (0 mine, 1 theirs) changed into its lines [s0:s1].
type hunk struct{ side, o0, o1, s0, s1 int }

// merge is diff3Merge of node-diff3 with its defaults: hunks touching or overlapping in base make one region, a region
// changed by one side only takes its lines, one changed by both alike is no conflict.
func merge(o, mine, theirs []string) []Part {
	sides := [2][]string{mine, theirs}
	var hunks []hunk
	for side, text := range sides {
		for _, s := range spans(o, text) {
			if !s.same {
				hunks = append(hunks, hunk{side, s.a0, s.a1, s.b0, s.b1})
			}
		}
	}
	sort.SliceStable(hunks, func(i, j int) bool { return hunks[i].o0 < hunks[j].o0 })

	var parts []Part
	var ok []string
	flush := func() {
		if len(ok) > 0 {
			parts = append(parts, Part{Lines: ok})
		}
		ok = nil
	}
	at := 0
	for i := 0; i < len(hunks); {
		start, end := hunks[i].o0, hunks[i].o1
		j := i + 1
		for ; j < len(hunks) && hunks[j].o0 <= end; j++ {
			end = max(end, hunks[j].o1)
		}
		ok = append(ok, o[at:start]...)
		if j == i+1 {
			h := hunks[i]
			ok = append(ok, sides[h.side][h.s0:h.s1]...)
		} else if a, b := region(sides, hunks[i:j], start, end); slices.Equal(a, b) {
			ok = append(ok, a...)
		} else {
			flush()
			parts = append(parts, Part{Mine: a, Theirs: b})
		}
		at, i = end, j
	}
	ok = append(ok, o[at:]...)
	flush()
	return parts
}

// region gives the lines of each side for the base lines [start:end] the hunks change, both sides having one at least.
func region(sides [2][]string, hunks []hunk, start, end int) (a, b []string) {
	var out [2][]string
	for side, text := range sides {
		s0, s1, o0, o1 := len(text), -1, end, start
		for _, h := range hunks {
			if h.side == side {
				s0, s1, o0, o1 = min(s0, h.s0), max(s1, h.s1), min(o0, h.o0), max(o1, h.o1)
			}
		}
		// The side's span grows by the base lines the other side's hunks add at either end.
		out[side] = text[s0-(o0-start) : s1+(end-o1)]
	}
	return out[0], out[1]
}

// title stands for the title line while merging a fork: no line of a note holds a NUL.
const title = "\x00title"

func untitled(text string) []string {
	lines := lines(text)
	if i := notetitle.Line(lines); i >= 0 {
		lines[i] = title
	}
	return lines
}

// untitledFork marks in the fork the line its base's title became, not merely its first heading: a title deleted in
// the fork (#176) is marked where it was, the next heading left as it is.
func untitledFork(base, mine string) []string {
	before, after := lines(base), lines(mine)
	from, to := notetitle.Line(before), notetitle.Line(after)
	if from < 0 {
		return untitled(mine)
	}
	for _, s := range spans(before, after) {
		if from >= s.a1 {
			continue
		}
		switch {
		case s.same:
			after[s.b0+from-s.a0] = title
		case to >= s.b0 && to < s.b1:
			after[to] = title
		default:
			after = slices.Insert(after, s.b0, title)
		}
		return after
	}
	return after
}

func mergeFork(base, mine, theirs string) []Part {
	original := lines(theirs)
	at := notetitle.Line(original)
	put := func(part []string) []string {
		out := make([]string, 0, len(part))
		for _, line := range part {
			if line != title {
				out = append(out, line)
			} else if at >= 0 {
				out = append(out, original[at])
			}
		}
		return out
	}
	parts := merge(untitled(base), untitledFork(base, mine), untitled(theirs))
	for i, part := range parts {
		if part.Conflict() {
			parts[i].Mine, parts[i].Theirs = put(part.Mine), put(part.Theirs)
		} else {
			parts[i].Lines = put(part.Lines)
		}
	}
	return parts
}
