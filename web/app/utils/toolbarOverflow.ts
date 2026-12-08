// The ⋯ button and the separator before it.
const moreWidth = 44;

/** How many groups, ending at ends, fit in width: all of them, or those that leave room for a ⋯ button of more px. */
export function fitGroups(ends: number[], width: number, more = moreWidth): number {
  const last = ends.at(-1);
  if (last === undefined || last <= width) return ends.length;
  return Math.max(
    ends.findIndex((end) => end > width - more),
    0,
  );
}
