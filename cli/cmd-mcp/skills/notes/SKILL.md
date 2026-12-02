---
name: notes
description: Help for the Tide tools that write notes, folders and tags - create_item, edit_note, replace_notes, rename_folder, move_item, tag_notes, rename_tag, delete_tag, save_search - and how to change a part without rewriting a note. Read before any write.
---

# Notes, folders and tags: write

Find the notes first with the `browse` skill. A note's first heading is its title, its `#hashtags` its tags.

| Tool | What it does | Main arguments |
|---|---|---|
| `create_item` | A note from markdown, several at once, or a folder | `content`, `notes`, `title` (a folder), `folder`, `tags` |
| `edit_note` | A passage, a section, the title, the whole text, pin, lock, or an earlier version back | `note`, `old` + `new` (`all`), `section` + `new`, `title`, `content`, `pin`, `lock`, `restore_version` |
| `replace_notes` | Replace a text in every note, or those of some folders, in one go | `find`, `replace`, `folders`, `folders_not`, `dry_run` |
| `rename_folder` | A folder's new title | `folder`, `title` |
| `move_item` | Notes or folders, with their content, into a folder | `items`, `folder` |
| `tag_notes` | Add or remove tags in the text of notes, given or found by the filters of `search_notes` | `notes` or the filters, `add`, `remove`, `ops`, `dry_run`, `summary` |
| `rename_tag` | Rename a tag in every note; fold it into another | `tags`, `to`, `merge`, `dry_run`, `summary` |
| `delete_tag` | Remove a tag from its notes | `tags`, `keep_empty` |
| `save_search` | Create, replace or delete a saved search | `search`, `name`, the filters of `search_notes`, `delete` |

## Change a part, never the whole

- Never rewrite a whole note to change a part: `edit_note` with `old` and `new` for a passage, `section` for a heading's body, `title` for the title.
- Tags go through `tag_notes`, never by rewriting: call `tags` once and reuse the existing spelling, decide the tags of the whole batch, then one `tag_notes`, `dry_run` first. It answers counts and diffs: no need to read the notes back.
- A text across many notes: `replace_notes`, `dry_run` first.
- Link to a note with an id copied from a tool result: `[Name](note:<id>)`.
- A locked note refuses every write but `edit_note` with `lock` false, `rename_tag` and `delete_tag`. Unlock only when the user asks.
- Every rewrite keeps the earlier text in `note_history`. Show the user the changed lines before a large edit.
