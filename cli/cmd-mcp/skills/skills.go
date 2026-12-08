// Package skills holds the skills shipped with Tide, one SKILL.md per folder in the Agent Skills format: how to use the
// tools for a task, served to agents by the Skills over MCP extension (#300). The server reads their names too: a skill
// of an account may not take one.
package skills

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

//go:embed */SKILL.md
var skillFiles embed.FS

// MaxName and MaxDescription are the Agent Skills limits of a name and of a description, in characters.
const (
	MaxName        = 64
	MaxDescription = 1024
)

// nameFormat is the Agent Skills format of a name: lowercase letters, digits and single hyphens.
var nameFormat = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// ValidName tells whether name is an Agent Skills name, which a client refuses otherwise.
func ValidName(name string) bool {
	return len(name) <= MaxName && nameFormat.MatchString(name)
}

// frontmatter is the start of a SKILL.md header pasted where only the description goes.
var frontmatter = regexp.MustCompile(`^(---|name\s*:|description\s*:)`)

// ValidDescription tells whether description is an Agent Skills description: 1 to MaxDescription characters, and not a
// pasted frontmatter, which an agent picking a skill could not read.
func ValidDescription(description string) bool {
	trimmed := strings.TrimSpace(description)
	return trimmed != "" && utf8.RuneCountInString(description) <= MaxDescription && !frontmatter.MatchString(trimmed)
}

// Skill is a shipped skill: its SKILL.md whole, and the frontmatter an agent picks it by.
type Skill struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	Metadata    struct {
		// ReadOnly marks a skill whose tools only read, the only ones a read-only token gets (as cmdmcp.AddTools).
		ReadOnly string `yaml:"read-only"`
	} `yaml:"metadata"`
	Content string `yaml:"-"`
	dir     string // the folder it is read from, which its name must be
}

// List gives the shipped skills, sorted by name; only those that read when readOnly.
func List(readOnly bool) ([]Skill, error) {
	files, err := fs.Glob(skillFiles, "*/SKILL.md")
	if err != nil {
		return nil, err
	}
	skills := make([]Skill, 0, len(files))
	for _, file := range files {
		skill, err := readSkill(file)
		if err != nil {
			return nil, err
		}
		if readOnly && skill.Metadata.ReadOnly != "true" {
			continue
		}
		skills = append(skills, skill)
	}
	return skills, nil
}

// readSkill reads the SKILL.md at file and its frontmatter, the YAML between its first two --- lines.
func readSkill(file string) (Skill, error) {
	content, err := skillFiles.ReadFile(file)
	if err != nil {
		return Skill{}, err
	}
	parts := bytes.SplitN(content, []byte("---\n"), 3)
	if len(parts) != 3 || len(parts[0]) != 0 {
		return Skill{}, fmt.Errorf("%s: no frontmatter", file)
	}
	skill := Skill{Content: string(content), dir: path.Base(path.Dir(file))}
	if err := yaml.Unmarshal(parts[1], &skill); err != nil {
		return Skill{}, fmt.Errorf("%s: %w", file, err)
	}
	return skill, nil
}
