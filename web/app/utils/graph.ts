/** The node of a tag: notes have uuids, no clash. The server names them the same (forcelayout.TagNode). */
export const tagNode = (tag: string) => `#${tag}`;

/**
 * The other named notes offered after [[, this one left out.
 * neighbors (Pro): the ones sharing the most tags with it first, those holding query joined to the few dozen notes the
 * API found; the sort being stable, the API's order stays between equals.
 */
export function linkTargets<N extends { id: string; title: string; path: string }>(
  notes: N[] | null | undefined,
  id: string | undefined,
  neighbors?: (N & { shared: number })[],
  query = '',
) {
  const shared = new Map(neighbors?.map((note) => [note.id, note.shared]));
  const found = new Set(notes?.map((note) => note.id));
  const near = (neighbors ?? []).filter(
    (note) => !found.has(note.id) && `${note.title}\n${note.path}`.toLowerCase().includes(query.toLowerCase()),
  );
  return [...(notes ?? []), ...near]
    .filter((note) => note.id !== id && note.title)
    .sort((a, b) => (shared.get(b.id) ?? 0) - (shared.get(a.id) ?? 0));
}

/** The notes of each cell of a grid of w × h cells (in the units of x and y), keyed "column,row". */
export function binNotes<N extends { x?: number; y?: number }>(notes: N[], w: number, h: number) {
  const cells = new Map<string, N[]>();
  for (const note of notes) {
    const key = `${Math.floor((note.x ?? 50) / w)},${Math.floor((note.y ?? 50) / h)}`;
    const cell = cells.get(key);
    if (cell) cell.push(note);
    else cells.set(key, [note]);
  }
  return cells;
}

/**
 * The highest count of each of the four shades, from the counts of the cells: cut on the counts themselves, so every
 * shade is used whatever the zoom; fewer than four when the counts are few (all 1: one shade, the darkest).
 */
export function shadeSteps(counts: number[]) {
  const sorted = counts.toSorted((a, b) => a - b);
  const at = (p: number) => sorted[Math.min(sorted.length - 1, Math.floor(p * sorted.length))] ?? 1;
  const steps = [...new Set([at(0.5), at(0.75), at(0.92), sorted.at(-1) ?? 1])];
  while (steps.length < 4 && steps[0]! > 1) steps.unshift(Math.max(1, Math.floor(steps[0]! / 2)));
  return steps.slice(-4);
}

/** The shade of a count, 0 (lightest) to 3, the steps of shadeSteps ending on the darkest. */
export function shadeOf(steps: number[], count: number) {
  const i = steps.findIndex((step) => count <= step);
  return (i < 0 ? steps.length - 1 : i) + 4 - steps.length;
}
