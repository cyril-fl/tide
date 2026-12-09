package notetitle

import (
	"strings"
	"testing"
)

func TestFrom(t *testing.T) {
	long := strings.Repeat("mot ", 20)
	cases := map[string]struct {
		content string
		want    string
	}{
		"heading":              {"# Courses\n\ndu pain", "Courses"},
		"first heading":        {"intro\n\n## Plan\n\n# Plus bas", "Plan"},
		"closing hashes":       {"## Plan ##", "Plan"},
		"heading marks":        {"# Les **bases** de [Go](http://go.dev)", "Les bases de Go"},
		"tags in heading":      {"# Courses #maison", "Courses"},
		"empty heading":        {"#\n\ntexte", "texte"},
		"first line":           {"du pain\net du lait", "du pain"},
		"skips tag lines":      {"#go #sql\n\nidée", "idée"},
		"skips blank lines":    {"\n\n   \ntexte", "texte"},
		"list item":            {"- [ ] acheter du pain", "acheter du pain"},
		"numbered":             {"1. un", "un"},
		"quote":                {"> cité", "cité"},
		"image":                {"![chat](a.png)", "chat"},
		"note link":            {"voir [[Courses]]", "voir Courses"},
		"resolved note link":   {"voir [Courses](note:11111111-1111-1111-1111-111111111111)", "voir Courses"},
		"rule":                 {"---\n\ntexte", "texte"},
		"code is not heading":  {"```sh\n# comment\n```\ntexte", "texte"},
		"only code":            {"```\ncode\n```", ""},
		"cut":                  {long, strings.TrimSpace(long[:MaxLength])},
		"cut runes":            {strings.Repeat("é", 60), strings.Repeat("é", MaxLength)},
		"only tags":            {"#go", ""},
		"empty":                {"", ""},
		"not a heading":        {"#hashtag\n#titre", ""},
		"heading over 50 kept": {"# " + long, strings.TrimSpace(long)},
	}
	for name, c := range cases {
		if got := From(c.content); got != c.want {
			t.Errorf("%s: From(%q) = %q, want %q", name, c.content, got, c.want)
		}
	}
}

func TestEmptySections(t *testing.T) {
	cases := map[string]struct {
		content string
		want    string
	}{
		"title only":           {"# Titre", "# Titre"},
		"filled":               {"# Titre\n\ntexte", ""},
		"subsection filled":    {"# Titre\n## A\ntexte", ""},
		"same level":           {"# Recette\n## Ingrédients\n- sel\n## Étapes\n\n## Notes\ntexte", "## Étapes"},
		"higher level":         {"# A\n### Sous\n## B\ntexte", "### Sous"},
		"at the end":           {"# Recette\n\ntexte\n### Étapes\n\n", "### Étapes"},
		"tags only":            {"# Recette\ntexte\n## Étapes\n#cuisine #idée", "## Étapes"},
		"code is something":    {"# Script\n```sh\n# comment\n```", ""},
		"heading in code":      {"# Script\ntexte\n```\n# a\n## b\n```", ""},
		"tag is not a heading": {"# Titre\n#tag texte", ""},
		"several":              {"# T\n## A\n## B\n", "## A|## B"},
		"setext empty":         {"Recette\n=======\n\nÉtapes\n------\n", "Étapes"},
		"setext filled":        {"Recette\n===\ntexte", ""},
		"setext two lines":     {"Ma\nrecette\n---\n## Étapes\ntexte", "Ma recette"},
		"rule after a list":    {"# Titre\n- sel\n---", ""},
		"rule after a blank":   {"# Titre\n\n---\n", ""},
		"indented is code":     {"# Titre\n    # pas un titre", ""},
		"indented after text":  {"# Titre\n## A\n\n    ## code\n## B\ntexte", ""},
	}
	for name, c := range cases {
		if got := strings.Join(EmptySections(c.content), "|"); got != c.want {
			t.Errorf("%s: EmptySections(%q) = %q, want %q", name, c.content, got, c.want)
		}
	}
}

func TestLine(t *testing.T) {
	cases := map[string]struct {
		content string
		want    int
	}{
		"heading":         {"# Courses\n\ndu pain", 0},
		"lower":           {"intro\n\n## Plan", 2},
		"indented 3":      {"   # Titre", 0},
		"indented 4":      {"    # code", -1},
		"code skipped":    {"```\n# not a title\n```\n# Titre", 3},
		"tilde fence":     {"~~~\n# a\n~~~\none", -1},
		"empty heading":   {"#\n# Titre", 1},
		"tags only":       {"# #maison\n# Titre", 1},
		"no space":        {"#hashtag\n# Titre\r", 1},
		"none":            {"texte", -1},
		"empty":           {"", -1},
		"same as Heading": {"> # quote\n# Vrai", 1},
	}
	for name, c := range cases {
		lines := strings.Split(c.content, "\n")
		if got := Line(lines); got != c.want {
			t.Errorf("%s: Line(%q) = %d, want %d", name, c.content, got, c.want)
		}
		if got := Line(lines); got >= 0 && Heading(c.content) != headingWords(strings.TrimRight(lines[got], "\r")) {
			t.Errorf("%s: Line reads %q, Heading %q", name, lines[got], Heading(c.content))
		}
	}
}
