---
name: browse
description: Help for the Tide tools that find and read notes - search_notes, saved_searches, list_folder, read_notes, note_links, note_history, tags - and how to read as little as possible in a big account. Read before locating or reading notes.
metadata:
  read-only: "true"
---

# Browse: find and read notes

Name a note or folder by its uuid or its path from the root (`/Folder/Note`); a path several notes share is ambiguous: use their ids. Tags are named without the `#`. Lists give 50 items and the total: page with `limit` and `offset` (`limit` 0 for all).

| Tool | What it does | Main arguments |
|---|---|---|
| `search_notes` | Notes matching a text and every filter given, with the line found and the total | `text`, `text_not`, `tags` (all), `tags_any`, `tags_not`, `folders`, `folders_not`, `untagged`, `max_length`, `edited_before`, `empty_sections`; `list` recent or duplicates instead of a search |
| `saved_searches` | The saved searches (the app's smart folders), or the notes of one | `search` (id or name) |
| `list_folder` | A folder's folders then notes, with the total | `folder` (root when empty), `tags`, `length`, `preview`, `dates`, `trash` |
| `read_notes` | Up to 50 notes, in the order asked | `notes`, `truncate` (only the start of each) |
| `note_links` | A note's links, backlinks and notes sharing its tags; without a note, every broken link | `note` |
| `note_history` | A note's earlier texts, newest first, or one of them | `note`, `version` |
| `tags` | All tags, most used first, or the notes of one | `tag`, `prefix`, `min_notes`, `similar` (typo, case, accent, plural groups) |

## Read as little as possible

1. Filter on the server: `search_notes` filters all hold at once (Idea AND (Cooking OR Drink) is `tags` [Idea], `tags_any` [Cooking, Drink]).
2. Preview with `read_notes` `truncate`, or `list_folder` with `preview`, `tags` or `length`, before reading in full.
3. Read in full only the notes that need it.

- Call `tags` once and keep the list.
- A search the user runs often may be saved: run it with `saved_searches` rather than rebuilding its filters.
- Find what decays: broken links with `note_links` without a note, duplicate titles with `search_notes` `list` duplicates, empty or title-only notes with `max_length`, empty headings with `empty_sections`, stale notes with `edited_before`.
- Subagents do not receive this skill: put the lines they need in their prompt.
