---
name: tagging
description: Tag many Tide notes in few calls - decide a batch's tags, then one tag_notes for the whole batch or on search filters, dry run first. Use for any tagging, retagging or tag cleanup.
---

# Tagging

Never read a note in full nor rewrite it to change its tags.

1. Call `tags` once: reuse the existing spelling (a case variant merges with the existing tag). Tags are named without the `#`.
2. Find the notes with the filters of `search_notes` (see the `search` skill) and preview them with `read_notes` `max_chars`.
3. Decide the tags of the whole batch first, then one `tag_notes`: its ops a group of notes each, or on the search filters directly. Run it with `dry_run` first, `summary` for counts only.
4. It answers counts and each note's diff: no need to read the notes back.

- A `#tag` in code, a link or an address is not read as a tag: `tag_notes` refuses to write one there.
- `rename_tag` renames a tag in every note; with `merge` it folds a tag into another (`dry_run` first). `delete_tag` removes a tag from every note.
- A `#hashtag` in a snippet tags the notes it starts.
