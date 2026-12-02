---
name: search
description: Find notes in a big Tide account while reading as little as possible - server-side filters, previews before full reads, paging. Use before any task that has to locate notes.
metadata:
  read-only: "true"
---

# Search

Find the candidates on the server, then read only what needs reading.

- Call `tags` once and keep the list: `tags` with `prefix` checks a tag exists, `tags` with a `tag` lists its notes.
- The filters of `search_notes` all hold at once, with or without a text: `tags`, `tags_any`, `tags_not` (Idea AND (Cooking OR Drink) is `tags [Idea]`, `tags_any [Cooking, Drink]`), `folders`, `folders_not`, `text_not` (the notes lacking a text), `untagged`, `max_length` (empty or title-only notes), `edited_before` (stale notes), `empty_sections` (headings left empty).
- Preview first: `read_notes` takes 50 notes, with `max_chars`, then read in full only those that need it. `list_folder` with `tags`, `length` or `preview` sorts a folder unread.
- Lists give 50 items and the total: page a big folder with `limit` and `offset`, one page per subagent.
- Name a note or folder by its uuid or its path from the root (`/Folder/Note`); a path several notes share is ambiguous (`search_notes` `list=duplicates` finds them): use their ids.
- `saved_searches` keeps a search the user runs often; run it instead of rebuilding its filters.
- Subagents do not receive this skill: put the lines they need in their prompt.
