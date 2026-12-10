package cmdmcp

import (
	"strings"

	"github.com/cyril-fl/tide/v2/cli/cmd-mcp/skills"
)

// Instructions tells an agent the cheap way through a big account, which its client puts in its system prompt: in the
// benchmark of #198, reading whole notes and rewriting them to tag them made most of the cost. It keeps the essentials
// and points to the skills for each task (#300), so it stays short at every request and the tool descriptions one
// sentence (#225). The writing tip is left out when readOnly, whose tools cannot write.
func Instructions(readOnly bool) string {
	list, err := skills.List(readOnly)
	if err != nil {
		panic(err) // the embedded files, which skills.TestList checks
	}
	names := make([]string, len(list))
	for i, skill := range list {
		names[i] = skill.Name
	}
	text := "The account's markdown notes, in folders. Name a note or folder by its uuid or its path from the root (/Folder/Note); " +
		"a path several notes share is ambiguous (search_notes list=duplicates finds them): use their ids. " +
		"A fork keeps its original's title, its path ends in @<number> (/Folder/Note@2); [[Note]] links the original, " +
		"[[Note@2]] the fork (unless a note is titled Note@2: [[Note@2!]] then). Tags are named without the #.\n" +
		"Read as little as possible: filter on the server with search_notes, preview with read_notes truncate before reading in full, " +
		"page lists of 50 with limit and offset.\n"
	if !readOnly {
		text += "Never rewrite a whole note to change a part: tag_notes for tags, edit_note with old, section or title for a passage. " +
			"Propose a rewrite as a fork (create_item fork_of) for the user to merge; edit_note merge when asked.\n"
	}
	return text + "How to do each task: the skills (Skills over MCP, or the resources skill://tide/<name>/SKILL.md): " + strings.Join(names, ", ") +
		"; the account's own at skill://<name>/SKILL.md. Subagents receive neither these instructions nor the skills: put the lines they need in their prompt."
}
