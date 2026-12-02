---
name: files
description: Help for the Tide tools of files - read_file, attach_file, export_notes, import_notes - images and attachments notes cite, and notes as markdown files. Read before handling a file or importing or exporting notes.
---

# Files: attachments and markdown

| Tool | What it does | Main arguments |
|---|---|---|
| `read_file` | An image or attachment a note cites; without a file, every file, largest first | `file` (the uuid in `/api/files/<uuid>`) |
| `attach_file` | Store a file and answer the markdown that cites it, to put in a note | `name` (with its extension), `data` (base64) |
| `export_notes` | Notes as markdown files, folders as directories | `folder` (all when empty) or `items`, `limit` |
| `import_notes` | Markdown files as notes, all or nothing; their directories become folders | `files` (each a `path` like `Folder/Note.md` and its content), `folder` |

- A file no note cites any more is deleted by the server: put the markdown `attach_file` answers into a note.
- An import refuses a folder name already taken: import into a new folder, or ask the user.
