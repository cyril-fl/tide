---
name: timeline
description: Create and maintain Tide timeline notes - chronological indexes of a theme, one table of periods and one section per period, entries linked to their notes. Use for a timeline, a chronological index, or any work on notes tagged Timeline.
---

# Timeline

A timeline note is a chronological index of one theme: the periods table gives the frame, one section per period holds the entries, each entry links to the note of the person, work or event when it exists.

Before starting, look for existing timelines (`search_notes` with `tags_any [Timeline]`) and a timeline snippet (`snippets`): read one, it is the model. If the user names another model, use that.

## Model

- One note per theme, titled `Timeline — <Theme>` (or the account's language and convention).
- A periods table `| Dates | Period | Description |`, dates first, one row per period. Dates `YYYY - YYYY`; an open period keeps its name alone (`16th century`). A description cell may link the note of the movement.
- One section per period, named exactly like the period's row, in the same order as the table.
- Entries under their period: `- YYYY - YYYY · [Name](note:<id>)` for a person, `- YYYY · [Event](note:<id>)` for an event or a work. An entry whose note does not exist yet stays plain, in the right chronological place.
- A sources section at the end, one link per line.
- Tags: `Timeline`, plus the theme's tag when there is one.

## Workflow

1. Read the model note and the snippet when there is one.
2. New timeline: create the note (`create_item`) from the snippet in the folder of the domain, fill the periods table first, then one section per period.
3. New entry: check its note exists (`search_notes` on the name) before writing the entry, and link it with the id from the result.
4. New period: add the row to the table and the section at its chronological place, never one without the other.
5. Maintenance: `note_links` lists the dead links to repair; entries left unlinked are reported to the user, never linked to a guessed note.

## Rules

- Dates are taken from the notes or the sources, never invented; an uncertain date is marked (`c. 1450`) and flagged.
- One date style across the note.
- Sections and table rows stay in the same order; entries stay chronological within a period.
- A period with no entry yet keeps its empty section: the table row marks it as known.
- Edits go through `edit_note` on the changed lines, never a whole-note rewrite.
