---
name: snippets
description: Help for the Tide tools of the account's snippets and agent skills - snippets, save_snippet, skills, save_skill. Read before reading or changing a snippet (a note skeleton inserted with /) or an account skill.
---

# Snippets and account skills

| Tool | What it does | Main arguments |
|---|---|---|
| `snippets` | The snippets: markdown the app inserts, or starts a note from | |
| `save_snippet` | Create, replace (same name) or delete a snippet, the others kept | `name`, `content`, `delete` |
| `skills` | The account's own agent skills; Advanced plan | |
| `save_skill` | Create, replace (same name) or delete an account skill, the others kept; Advanced plan | `name` (lowercase letters, digits, hyphens), `description`, `content`, `delete` |

- Read the existing snippets before writing one, and follow their style.
- A `#hashtag` in a snippet tags the notes it starts.
- An account skill is served at `skill://<name>/SKILL.md`; its name may not be one shipped with Tide.
