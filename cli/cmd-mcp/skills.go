package cmdmcp

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"path"

	"gopkg.in/yaml.v3"
)

// skillFiles are the skills shipped with Tide, one SKILL.md per folder in the Agent Skills format: how to use the tools
// for a task, served to agents by the Skills over MCP extension (#300).
//
//go:embed skills/*/SKILL.md
var skillFiles embed.FS

// Skill is a shipped skill: its SKILL.md whole, and the frontmatter an agent picks it by.
type Skill struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	Metadata    struct {
		// ReadOnly marks a skill whose tools only read, the only ones a read-only token gets (as AddTools).
		ReadOnly string `yaml:"read-only"`
	} `yaml:"metadata"`
	Content string `yaml:"-"`
	dir     string // the folder it is read from, which its name must be
}

// Skills are the shipped skills, sorted by name; only those that read when readOnly.
func Skills(readOnly bool) ([]Skill, error) {
	files, err := fs.Glob(skillFiles, "skills/*/SKILL.md")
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
