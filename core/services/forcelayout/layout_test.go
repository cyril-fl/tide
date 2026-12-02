package forcelayout

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"testing"
)

func note(id string, tags ...string) Note { return Note{ID: id, Tags: tags} }

func layout(t *testing.T, notes []Note, links []Link) map[string]Point {
	t.Helper()
	positions, err := Simulate(notes, links, nil)
	if err != nil {
		t.Fatal(err)
	}
	return Fit(positions)
}

func distance(positions map[string]Point, a, b string) float64 {
	return math.Hypot(positions[a].X-positions[b].X, positions[a].Y-positions[b].Y)
}

func pull(edges []Edge, source, target string) Edge {
	for _, edge := range edges {
		if edge.Source == source && edge.Target == target {
			return edge
		}
	}
	return Edge{}
}

func TestEmptyAndSingle(t *testing.T) {
	if got := layout(t, nil, nil); len(got) != 0 {
		t.Errorf("no note: %v", got)
	}
	if got := layout(t, []Note{note("a")}, nil)["a"]; got != (Point{50, 50}) {
		t.Errorf("one note at %v, want the center", got)
	}
}

func TestTagsAreNodes(t *testing.T) {
	got := slices.Sorted(maps.Keys(layout(t, []Note{note("a", "go"), note("b", "go")}, nil)))
	if want := []string{"#go", "a", "b"}; !slices.Equal(got, want) {
		t.Errorf("nodes %v, want %v", got, want)
	}
}

func TestRareTagPullsHarder(t *testing.T) {
	notes := []Note{note("a", "rare", "common"), note("b", "rare", "common")}
	for _, id := range "cdefgh" {
		notes = append(notes, note(string(id), "common"))
	}
	edges := Edges(notes, nil)
	if pull(edges, "a", "#rare").Strength <= pull(edges, "a", "#common").Strength {
		t.Error("the rare tag does not pull harder")
	}
	// c has the common tag alone: the whole of its weight, where a splits it in two.
	if c, a := pull(edges, "c", "#common").Strength, pull(edges, "a", "#common").Strength; math.Abs(c-2*a) > 1e-12 {
		t.Errorf("c pulled %v, a %v", c, a)
	}
	if Edges([]Note{note("a", "all"), note("b", "all")}, nil)[0].Strength <= 0 {
		t.Error("a tag on every note no longer holds them")
	}
	if got := Edges([]Note{note("a", "go")}, nil)[0].Strength; got != 1 {
		t.Errorf("a lone note pulled %v, want 1", got)
	}
}

func TestBigTagKeepsNotesFurther(t *testing.T) {
	var notes []Note
	for i := range 30 {
		tags := []string{"big"}
		if i < 2 {
			tags = append(tags, "small")
		}
		notes = append(notes, note(fmt.Sprintf("n%d", i), tags...))
	}
	edges := Edges(notes, nil)
	if pull(edges, "n0", "#big").Distance <= pull(edges, "n0", "#small").Distance {
		t.Error("the big tag is not further away")
	}
}

func TestSmallTagAndLinkGatherCloser(t *testing.T) {
	var notes []Note
	for i := range 40 {
		notes = append(notes, note(fmt.Sprintf("n%d", i), "big"))
	}
	notes[0].Tags = append(notes[0].Tags, "small")
	notes[1].Tags = append(notes[1].Tags, "small")
	positions := layout(t, notes, []Link{{"n2", "n3"}})
	spread := distance(positions, "n10", "n20")
	if got := distance(positions, "n0", "n1"); got >= spread {
		t.Errorf("small tag %v, big %v", got, spread)
	}
	if got := distance(positions, "n2", "n3"); got >= spread {
		t.Errorf("linked %v, big %v", got, spread)
	}
}

func TestNotesGatherAroundTheirTag(t *testing.T) {
	groups := map[string][]string{"go": {"a", "b", "c"}, "cuisine": {"d", "e", "f"}}
	var notes []Note
	for _, tag := range []string{"go", "cuisine"} {
		for _, id := range groups[tag] {
			notes = append(notes, note(id, tag))
		}
	}
	positions := layout(t, notes, nil)
	for tag, ids := range groups {
		other := map[string]string{"go": "cuisine", "cuisine": "go"}[tag]
		for _, id := range ids {
			if distance(positions, id, TagNode(tag)) >= distance(positions, id, TagNode(other)) {
				t.Errorf("%s nearer %s", id, other)
			}
		}
	}
}

func TestLinkAlonePullsTogether(t *testing.T) {
	positions := layout(t, []Note{note("a"), note("b"), note("c")}, []Link{{"a", "b"}})
	for id, at := range positions {
		if math.IsNaN(at.X) || math.IsNaN(at.Y) || math.IsInf(at.X, 0) || math.IsInf(at.Y, 0) {
			t.Errorf("%s at %v", id, at)
		}
	}
	if distance(positions, "a", "b") >= distance(positions, "a", "c") {
		t.Error("the link does not pull a and b together")
	}
}

func TestEveryNoteInTheView(t *testing.T) {
	var notes []Note
	for i := range 80 {
		notes = append(notes, note(fmt.Sprintf("n%d", i), "go"))
	}
	positions := layout(t, notes, []Link{{"n0", "n1"}})
	if len(positions) != 81 {
		t.Fatalf("%d positions, want 81", len(positions))
	}
	for id, at := range positions {
		if at.X < margin || at.X > 100-margin || at.Y < margin || at.Y > 100-margin {
			t.Errorf("%s at %v, out of the view", id, at)
		}
	}
}

// Past collideLimit the collisions stop: the graph must still settle and stay in the view.
func TestBigGraph(t *testing.T) {
	var notes []Note
	for i := range 2000 {
		notes = append(notes, note(fmt.Sprintf("n%d", i), fmt.Sprintf("t%d", i%7), fmt.Sprintf("u%d", i%31)))
	}
	positions := layout(t, notes, []Link{{"n0", "n1"}, {"n1", "n2"}})
	if len(positions) != 2000+7+31 {
		t.Fatalf("%d positions", len(positions))
	}
	for id, at := range positions {
		if !(at.X >= margin && at.X <= 100-margin && at.Y >= margin && at.Y <= 100-margin) {
			t.Fatalf("%s at %v", id, at)
		}
	}
}

func TestSameNotesSameMap(t *testing.T) {
	notes, links := []Note{note("a", "go"), note("b", "go"), note("c")}, []Link{{"a", "c"}}
	if a, b := layout(t, notes, links), layout(t, notes, links); !maps.Equal(a, b) {
		t.Errorf("two maps: %v, %v", a, b)
	}
}

func TestSignature(t *testing.T) {
	notes := []Note{note("a", "go"), note("b")}
	if Signature(notes, nil) != Signature([]Note{note("a", "go"), note("b")}, nil) {
		t.Error("the same graph gives two signatures")
	}
	if Signature(notes, nil) == Signature([]Note{note("a", "web"), note("b")}, nil) {
		t.Error("a changed tag keeps the signature")
	}
	if Signature(notes, nil) == Signature(notes, []Link{{"a", "b"}}) {
		t.Error("a new link keeps the signature")
	}
}

func TestWarmStart(t *testing.T) {
	var notes []Note
	for _, id := range "abc" {
		notes = append(notes, note(string(id), "go"))
	}
	for _, id := range "def" {
		notes = append(notes, note(string(id), "cuisine"))
	}
	saved, err := Simulate(notes, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	warm, err := Simulate(append(notes, note("g", "cuisine")), nil, saved)
	if err != nil {
		t.Fatal(err)
	}
	before, after := Fit(saved), Fit(warm)
	for _, id := range "abcdef" {
		if math.Hypot(before[string(id)].X-after[string(id)].X, before[string(id)].Y-after[string(id)].Y) >= 10 {
			t.Errorf("%c moved", id)
		}
	}
	if distance(warm, "g", "#cuisine") >= distance(warm, "g", "#go") {
		t.Error("the new note did not join its tag")
	}
}

// Past sampleLimit a sample is placed first: every note still gets its place, and a small tag still gathers its notes.
func TestFromSample(t *testing.T) {
	var notes []Note
	for i := range sampleLimit + 1000 {
		tags := []string{fmt.Sprintf("t%d", i%5)}
		if i%700 == 0 {
			tags = append(tags, "small")
		}
		notes = append(notes, note(fmt.Sprintf("n%d", i), tags...))
	}
	positions := layout(t, notes, []Link{{"n0", "n1"}})
	if len(positions) != len(notes)+5+1 {
		t.Fatalf("%d positions", len(positions))
	}
	// All four have the tag t0, the first two the small one too.
	if small, big := distance(positions, "n0", "n700"), distance(positions, "n5", "n705"); small >= big {
		t.Errorf("small tag %v, big %v", small, big)
	}
	if again := layout(t, notes, []Link{{"n0", "n1"}}); !maps.Equal(positions, again) {
		t.Error("two maps")
	}
}

// Several new notes beside the same placed node must not start at the same point: Barnes-Hut cannot split them.
func TestWarmStartManyNew(t *testing.T) {
	notes := []Note{note("a", "go"), note("b", "go")}
	saved, err := Simulate(notes, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Simulate(append(notes, note("c", "go"), note("d", "go")), nil, saved); err != nil {
		t.Fatal(err)
	}
}

// Pins a few positions, cold and warm: a refactor of the simulation must not move them.
func TestPinnedPositions(t *testing.T) {
	notes := []Note{note("a", "go"), note("b", "go", "web"), note("c", "web")}
	cold, err := Simulate(notes, []Link{{"a", "c"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	warm, err := Simulate(append(notes, note("d", "go")), nil, cold)
	if err != nil {
		t.Fatal(err)
	}
	got := []Point{cold["a"], cold["#web"], warm["d"], warm["b"]}
	want := []Point{{44.73753073484609, -32.82298383080613}, {-106.40199709284302, -7.081409646449655},
		{157.04961061101875, 58.33328755033722}, {-18.931583991169042, 49.16159630436704}}
	// Not bit for bit: arm64 fuses multiply-adds, amd64 does not, so the last digits differ between a Mac and CI.
	for i := range want {
		if math.Abs(got[i].X-want[i].X) > 1e-9 || math.Abs(got[i].Y-want[i].Y) > 1e-9 {
			t.Errorf("got %v, want %v", got, want)
			break
		}
	}
}
