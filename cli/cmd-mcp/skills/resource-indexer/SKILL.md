---
name: resource-indexer
description: Scan a Tide folder of links, references, snippets or notes and write a structured table of contents of the resources into an index note the user picks, whatever the subject.
---

# Resource indexer

Index resources collected in Tide notes. The subject is open: development, design, cooking, politics, travel, reading or any other.

## Workflow

1. Inspect the requested folder (`list_folder`, then `read_notes`), subfolders included unless the user limits the scope.
2. Apply the scope the user gives on top of the folder: required tags (`tags_all`), accepted tags (`tags_any`), excluded tags (`tags_none`), keywords, or a description of what belongs. Do not silently broaden a tag filter.
3. Use the description to judge relevance only when tags do not decide. Mention briefly a note excluded as out of scope.
4. Extract each distinct resource: web links, repositories, books, videos, tools, recipes, people, documents. Keep the original URL, meaningful query parameters included.
5. Deduplicate by canonical URL or another stable identifier.
6. Infer a hierarchy from the content: broad subject areas first, narrower subsections only when they clarify.
7. Use a small, coherent set of resource types (for example Tool, Library, Learning, Reference, Inspiration, Project): types say what a resource is, headings say the subject.
8. List the notes tagged `Index` and ask the user which one receives the resources. Never infer the target, never create one without being asked.
9. Columns: normally resource, type and description, the name and link in the same cell; another column only when the source gives reliable data (author, year, language, format).
10. No workflow explanations, generation metadata or notes about the input notes in the result unless asked.
11. Update only the chosen index, with `edit_note`: add new resources, improve existing entries. Never remove an indexed resource because its source note is gone; prune only when the user asks.
12. After the update, offer to keep the source notes or move them to the trash, naming what would be affected. Move nothing until the user confirms the exact scope, and never the index note or its folder.

## Quality

- Useful classification over exhaustive metadata.
- Short, factual descriptions; no claim the note or the resource's title does not support.
- A note mixing unrelated resources: classify each resource separately.
- Readable names as link labels.
- Keep uncertainty rather than guessing a subject or type.
- Report what was indexed, where, and any ambiguous or unreachable resource.
