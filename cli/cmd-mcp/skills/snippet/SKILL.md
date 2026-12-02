---
name: snippet
description: Create or update a Tide snippet (a reusable note skeleton inserted with /) in the style of the account's existing snippets. Use for a new snippet, template or note model, or to change one.
---

# Snippet

A snippet is plain markdown inserted as is. Tide replaces nothing and has no fields: never use `{{placeholder}}`.

## Workflow

1. Read `snippets` (all of them) and 1-3 real notes of the kind the snippet serves. The existing snippets and notes are the model: their heading levels, entry format and tags.
2. Propose the full snippet to the user first, with what changes and why. Save with `save_snippet` (name, content) only after the user agrees. It replaces a snippet of the same name.
3. Give the saved text back in full when asked.

## Style

- Title first, in a comment: `<!-- # Recipe name -->`, then the other headings at the level of the real notes.
- Holes are empty: an empty list item `- `, an empty table row, `[[]]` for a link, an empty line for text. A visible example of the format is one line, kept in a comment.
- Everything optional is a `<!-- -->` comment: extra categories, sources, hints. A comment leaves nothing to clean up.
- Adaptable by renaming a heading and adding others, never by listing every possible category.
- A name already in the title is not repeated in the body.
- Tags last, only the ones every note of that kind carries. Check `tags` for the exact spelling. No `#tag` in a comment.
- Link to notes with `[[Name]]`, never `note:<id>`: an id written in a skeleton is a broken link.

## Boundaries

- Touch only the snippet asked for. Existing notes are not rewritten to match a new snippet.
- Keep it short: do more with fewer sections rather than more sections.
