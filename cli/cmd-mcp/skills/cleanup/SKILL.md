---
name: cleanup
description: Find and repair what decays in a Tide account - broken links, duplicate paths, empty or title-only notes, empty sections, untagged and stale notes. Use for "clean up", "broken links", "duplicates", "empty notes".
---

# Cleanup

Find first, report, then fix only what the user agrees to.

- Broken links: `note_links` without a note lists them. Point each to the live note (its id from a tool result) or unlink the name when there is none, with `edit_note` `old`/`new`.
- Duplicates: `search_notes` `list=duplicates` lists the paths several notes share. Report them; merge or rename only when the user says which copy wins.
- Empty or title-only notes: `search_notes` `max_length`. Headings left empty: `search_notes` `empty_sections`. Untagged notes: `untagged`. Stale notes: `updated_before`.
- Preview with `read_notes` `max_chars` before deciding; delete with `delete_item` only after the user confirms the exact list. Deletions go to the trash (`restore_item` gives them back).
- Report per kind: how many found, what was fixed, what waits for a decision.
