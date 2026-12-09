import type { MergeRow } from '../types/items';

// A part of POST /api/merge (#343): lines both sides agree on, or a conflict, lines changed on both sides in the same
// place with its rows. The API's schema has every field optional, an answer holds one shape or the other.
export type MergePart = { lines: string[] } | { mine: string[]; theirs: string[]; rows: MergeRow[] };

export type Choice = 'mine' | 'theirs' | 'both';

/** The lines a choice keeps: the lines in both always, this side's, the other's or all. */
export const choose = (rows: MergeRow[], choice: Choice) =>
  rows.map((row) => row.kind === 'same' || choice === 'both' || (choice === 'mine') === (row.kind === 'added'));

/**
 * The text of a conflict from the lines kept. In a changed block this side's lines come first, then a blank line
 * between the two sides, or two paragraphs would read as one.
 */
export function pickedLines(rows: MergeRow[], picked: boolean[]): string[] {
  const lines: string[] = [];
  let mine: string[] = [];
  let theirs: string[] = [];
  const flush = () => {
    lines.push(...mine, ...(mine.length && theirs.length ? [''] : []), ...theirs);
    mine = [];
    theirs = [];
  };
  rows.forEach((row, index) => {
    if (row.kind === 'same') {
      flush();
      lines.push(row.line);
    } else if (picked[index]) (row.kind === 'added' ? mine : theirs).push(row.line);
  });
  flush();
  return lines;
}

/** The text of the parts, each conflict with its lines picked, all of them by default. */
export function mergedText(parts: MergePart[], picks: string[][] = []) {
  let conflict = 0;
  return parts
    .flatMap((part) => {
      if ('lines' in part) return part.lines;
      return picks[conflict++] ?? pickedLines(part.rows, choose(part.rows, 'both'));
    })
    .join('\n');
}
