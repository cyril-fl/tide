package skills

import (
	"testing"
	"unicode/utf8"
)

// TestList checks each shipped SKILL.md against the Agent Skills format: a client refuses a skill whose name is not
// its folder's, or whose description is empty or too long.
func TestList(t *testing.T) {
	skills, err := List(false)
	if err != nil {
		t.Fatal(err)
	}
	if len(skills) == 0 {
		t.Fatal("no skill shipped")
	}
	for _, skill := range skills {
		if !ValidName(skill.Name) {
			t.Errorf("name %q is not lowercase letters, digits and hyphens (64 at most)", skill.Name)
		}
		if skill.Description == "" || utf8.RuneCountInString(skill.Description) > MaxDescription {
			t.Errorf("%s: description of %d characters, want 1 to %d", skill.Name, utf8.RuneCountInString(skill.Description), MaxDescription)
		}
		if skill.dir != skill.Name {
			t.Errorf("name %q in folder %q: they must match", skill.Name, skill.dir)
		}
	}
}

// TestListReadOnly gives a read-only token only the skills marked read-only, as cmdmcp.AddTools gives it the reading
// tools.
func TestListReadOnly(t *testing.T) {
	all, err := List(false)
	if err != nil {
		t.Fatal(err)
	}
	reading, err := List(true)
	if err != nil {
		t.Fatal(err)
	}
	if len(reading) == 0 || len(reading) >= len(all) {
		t.Fatalf("read-only skills = %d of %d, want some but not all", len(reading), len(all))
	}
	for _, skill := range reading {
		if skill.Metadata.ReadOnly != "true" {
			t.Errorf("%s given to a read-only token", skill.Name)
		}
	}
}

func TestValidName(t *testing.T) {
	for name, want := range map[string]bool{
		"cuisine": true, "my-skill-2": true, "": false, "Cuisine": false, "a--b": false, "-a": false, "a_b": false,
		string(make([]byte, MaxName+1)): false,
	} {
		if got := ValidName(name); got != want {
			t.Errorf("ValidName(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestValidDescription(t *testing.T) {
	for description, want := range map[string]bool{
		"Index cooking notes by region.": true, "A name: then a colon": true, "": false, " ": false,
		"name: cuisine\ndescription: x": false, "  description: x": false, "---\nname: x\n---": false,
		string(make([]rune, MaxDescription+1)): false,
	} {
		if got := ValidDescription(description); got != want {
			t.Errorf("ValidDescription(%q) = %v, want %v", description, got, want)
		}
	}
}
