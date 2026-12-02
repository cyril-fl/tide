package cmdmcp

import (
	"regexp"
	"testing"
	"unicode/utf8"
)

// skillName is the Agent Skills format of a name: lowercase letters, digits and single hyphens, 64 characters at most.
var skillName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// TestSkills checks each shipped SKILL.md against the Agent Skills format: a client refuses a skill whose name is not
// its folder's, or whose description is empty or too long.
func TestSkills(t *testing.T) {
	skills, err := Skills(false)
	if err != nil {
		t.Fatal(err)
	}
	if len(skills) == 0 {
		t.Fatal("no skill shipped")
	}
	for _, skill := range skills {
		if !skillName.MatchString(skill.Name) || len(skill.Name) > 64 {
			t.Errorf("name %q is not lowercase letters, digits and hyphens (64 at most)", skill.Name)
		}
		if skill.Description == "" || utf8.RuneCountInString(skill.Description) > 1024 {
			t.Errorf("%s: description of %d characters, want 1 to 1024", skill.Name, utf8.RuneCountInString(skill.Description))
		}
		if skill.dir != skill.Name {
			t.Errorf("name %q in folder %q: they must match", skill.Name, skill.dir)
		}
	}
}

// TestSkillsReadOnly gives a read-only token only the skills marked read-only, as AddTools gives it the reading tools.
func TestSkillsReadOnly(t *testing.T) {
	all, err := Skills(false)
	if err != nil {
		t.Fatal(err)
	}
	reading, err := Skills(true)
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
