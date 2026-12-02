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

/**
 * The cell holding notes nearest to (x, y), like a phone keyboard widening its keys: the empty space around a cell is
 * its target. x, y in px from the grid's corner, a cell `cell` px wide every `step` px; only cells within `reach` px of
 * their edge count. The current cell holds unless another is `stick` px closer: no flicker between two neighbors.
 */
export function cellNear(
  x: number,
  y: number,
  { step, cell, reach, stick }: { step: number; cell: number; reach: number; stick: number },
  has: (key: string) => boolean,
  current: string | null,
) {
  const distance = (col: number, row: number) =>
    Math.hypot(Math.max(col * step - x, 0, x - col * step - cell), Math.max(row * step - y, 0, y - row * step - cell));
  let best: { key: string; d: number } | null = null;
  for (let col = Math.floor((x - reach - cell) / step); col <= Math.floor((x + reach) / step); col++)
    for (let row = Math.floor((y - reach - cell) / step); row <= Math.floor((y + reach) / step); row++) {
      const key = `${col},${row}`;
      const d = distance(col, row);
      if (d <= reach && has(key) && (!best || d < best.d)) best = { key, d };
    }
  if (best && current && current !== best.key && has(current)) {
    const [col, row] = current.split(',').map(Number) as [number, number];
    if (distance(col, row) <= Math.min(reach, best.d + stick)) return current;
  }
  return best?.key ?? null;
}

/** How many of the notes carry each #tag. */
export function countTags(notes: { tags?: string[] }[]) {
  const counts = new Map<string, number>();
  for (const note of notes) for (const tag of note.tags ?? []) counts.set(tag, (counts.get(tag) ?? 0) + 1);
  return counts;
}

/** The notes each shade stands for, for the legend: 1, 2–3, 4–9…; the lighter shades unused (no range) when few. */
export function shadeLegend(shades: number[], steps: number[]) {
  let low = 1;
  const ranges = steps.map((step) => {
    const range = { text: low === step ? `${step}` : `${low}–${step}`, high: step };
    low = step + 1;
    return range;
  });
  return shades.map((amount, i) => ({ amount, range: ranges[i - (shades.length - ranges.length)] }));
}

// The room of a tag label: spread, the labels keep one per region of this size.
const TAG_CELL = { width: 96, height: 24 };

/**
 * The tags to label, the most carried first, at their place on a screen of box (at: undefined for a tag without one),
 * clear of its edges, at most max; spread: one per region of the screen, the others left out.
 */
export function placeTagLabels(
  counts: Map<string, number>,
  at: (tag: string) => { x: number; y: number } | undefined,
  box: { width: number; height: number },
  { spread, max }: { spread: boolean; max: number },
) {
  const shown: { tag: string; x: number; y: number }[] = [];
  for (const [tag] of [...counts].sort((a, b) => b[1] - a[1])) {
    const point = at(tag);
    if (!point) continue;
    const { x, y } = point;
    if (x < 16 || y < 8 || x > box.width - 16 || y > box.height - 8) continue;
    if (spread && shown.some((o) => Math.abs(o.x - x) < TAG_CELL.width && Math.abs(o.y - y) < TAG_CELL.height))
      continue;
    shown.push({ tag, x, y });
    if (shown.length >= max) break;
  }
  return shown;
}
