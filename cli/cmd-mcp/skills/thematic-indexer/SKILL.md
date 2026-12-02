---
name: thematic-indexer
description: Maintain an existing Tide note as a structured thematic index from source notes, whatever the subject. Use when the user names an index note to fill or update from other notes.
---

# Thematic indexer

Maintain an existing Tide note that acts as an index for a subject. This is not a generic link table: the target note is the durable, curated result.

## Inputs

The user names the target index note. They may also give a source folder, tags, exclusions, or a short description of the content to include.

Do not choose an index from its title, folder, tags or subject. If the target is missing, list the notes tagged `Index` and ask which one to use.

## Workflow

1. Read the target index note before changing it. Its headings, tables, naming and layout are the model.
2. Find the source notes with `search_notes`: required tags are `tags_all`, accepted tags `tags_any`, excluded tags `tags_none`. Use the description only to resolve semantic relevance.
3. Extract thematic entries from the source notes: a recipe, place, book, person, concept, film, tool, or anything else fitting the subject.
4. Deduplicate entries by their Tide note, a stable identity or a normalized name. Update an existing index entry instead of adding a second one.
5. Organize entries by the target note's subject and a useful hierarchy: headings for a parent level and a table for its children rather than one flat table. Do not impose a taxonomy from another subject.
6. Prefer small tables under meaningful headings. Keep the entry name and its note link in the same cell. Useful columns are usually name, description and note.
7. Link an entry to its Tide note when one exists (the id from a tool result); otherwise leave it unlinked unless the target's convention says otherwise.
8. Keep external links out of entry tables: put them in a sources section at the bottom, before the tags.
9. Keep existing index entries even when their source note is gone. Remove entries only when the user asks.
10. Update only the target index note, with `edit_note` on the changed parts. Never rewrite or split source notes.
11. After a successful update, ask whether the source notes should be kept or moved to the trash. Move nothing until the user confirms the exact scope.

## Boundaries

- Write directly to the selected index; no intermediate resource index.
- Do not invent descriptions, categories, links or relationships the source notes do not support.
- Keep the index concise; no workflow metadata, no list of source notes.
- Keep the target's tags unless the user asks to change them.
