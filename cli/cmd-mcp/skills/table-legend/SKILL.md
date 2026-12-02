---
name: table-legend
description: Keep icon-based tables readable through one legend note per domain - the meanings live in a "Legend — <domain>" note, the tables carry the icons only and embed it. Use when creating or editing a table or index whose cells use icons (colors, ratings, types).
---

# Table legend

Tables that classify by icons stay compact: the cells carry the icon only, and one legend note per domain holds the meanings. Labels are never repeated next to the icons inside the tables.

## Model

When the account already has a legend note (`search_notes` on the `Legend` or `Légende` tag or title), read it and one note that uses it: they are the model. If the user names another model, use that.

- One legend note per domain, titled `Legend — <domain>` (or the account's language), kept next to the notes it serves. Its body is one table `| Icon | Meaning |`, plus a `##` per family of icons when the domain has several. Tagged with the domain's tag and the legend tag.
- Consumer notes embed the legend once, after their last table or section that uses the icons: `![[<exact title of the legend note>]]`, emoji included. A partial title never resolves and shows a dead link.
- Tables use the icon alone in the cell (`| Riesling | 🟡 |`), never `🟡 White`. An origin column carries the flag alone. A table written by hand keeps its pipes aligned across rows, so the source reads as well as the render.
- An index one level down (the regions of a country, the sub-themes of a domain) lives in the note above under a `##` that names the level, as a simple list: `- [Region](note:<id>) 🟡 🔴`, plain text while it waits for its note.
- Side information that does not fit a cell or an item goes in a callout after the table or list it completes: `> [!note]` for context, `> [!tip]` for a fun fact or an alias.

## Workflow

1. Find the legend note. Reuse it; never a second legend for the same domain.
2. A new icon is added to the legend note first, then used in tables, never the other way round.
3. In each note that uses the icons, add or repair the legend embed after the last table or section that uses them.
4. Changing or retiring an icon or a meaning happens in the legend note first, then in the consumers if the icon itself changed.

## Rules

- A meaning that is not in the legend note is invented: either it is sure (add the row to the legend and say so) or leave the cell empty and report it.
- One meaning per icon across the domain; a collision is reported, never resolved silently. Flags stand for themselves, and the legend note says so in one line.
- The legend note holds meanings only, no data about a particular entry.
- Edits go through `edit_note` on the changed lines, never a whole-note rewrite.
