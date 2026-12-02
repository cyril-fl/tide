---
name: list-keeper
description: Maintain a Tide list note (dishes, books, ideas) as a list - link each entry to its note when one exists, report dead links and entries without a note, never turn it into tables or an index. Use to link, clean or update a list note.
---

# List keeper

A list note stays a list. This skill only makes the entries that have a note clickable and keeps the list clean.

## Workflow, one note at a time

1. Read the note in full. Its headings, order, wording and tags are the model.
2. For each entry, look for its note: `search_notes` on the entry's key words, then `read_notes` with `max_chars 300` on the candidates to check it is the same thing. When two copies exist, ask, or take the most recently updated outside archive and trash folders.
3. Show the user the changed lines only (before → after), then the report. Write nothing before the user agrees.
4. Write each change with `edit_note` `old`/`new` on the line, never a whole-note rewrite.
5. Next note only after the user checks this one.

## Rules

- Link the entry's own words: `- Stuffed pasta` → `- [Stuffed pasta](note:<id>)`, the id copied from a tool result, never typed by hand. Text after the name stays outside the link.
- A link to a note that no longer exists (`note_links`): point it to the live copy, or unlink the name if there is none.
- Keep everything else as it is: lists, sub-lists, emoji, headings, order, tags. No tables, no new sections, no descriptions.
- A note that matches but is not in the list: report it, add it only if the user says so, as one more list item under the right heading.
- An entry with no note stays plain text.
- Duplicate list notes (same title twice): report them, do not merge.

## Report

Per note: entries linked, links fixed, entries without a note, notes that could join the list. Short, in the user's language.
