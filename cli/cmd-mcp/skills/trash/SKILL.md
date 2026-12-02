---
name: trash
description: Help for the Tide tools of the trash - delete_item, list_folder trash, restore_item. Read before removing or restoring notes and folders.
---

# Trash

| Tool | What it does | Main arguments |
|---|---|---|
| `delete_item` | Trash notes, or folders with their content | `items`, `recursive` (for folders) |
| `list_folder` | With `trash`, what was removed, last first | `trash` |
| `restore_item` | Take notes or folders out of the trash, with what was trashed with them | `items` (uuids from `list_folder` `trash`) |

- Delete only after the user confirms the exact list; report what was removed.
- `delete_tag` trashes the notes it leaves empty unless `keep_empty`.
