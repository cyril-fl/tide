---
name: editing
description: Change part of a Tide note or a text across many notes without rewriting them whole - edit_note with old, section or title, replace_notes, locked notes, history and trash. Use for any edit of existing notes.
---

# Editing

- Never rewrite a whole note to change a part: `edit_note` with `old` (and `new`) for a passage, `section` for a heading's body, `title` for the title. Tags go through `tag_notes` (see the `tagging` skill).
- Across notes: `replace_notes` replaces a text everywhere it appears, `dry_run` first.
- Link to a note with an id copied from a tool result (`[Name](note:<id>)`), never an id typed by hand.
- A locked note (`readonly` in answers) refuses every write but `edit_note` with `lock` false, `rename_tag` and `delete_tag`. Unlock only when the user asks.
- Rewrites keep the earlier text in `note_history`; deletions go to the trash (`list_folder` trash, `restore_item`). Show the user the changed lines before a large edit.
