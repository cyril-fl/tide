/** A change that can be undone, then done again: each returns undefined when it fails. */
type Step = { undo: () => Promise<unknown>; redo: () => Promise<unknown> };
// The moves and deletions of this tab, for ⌘Z and ⌘Y: a new one forgets what was undone.
const done: Step[] = [];
let undone: Step[] = [];
// They run one after the other: a ⌘Z pressed once the list changed, but before its step is recorded, waits for it.
let queue: Promise<unknown> = Promise.resolve();
export function inTurn<T>(change: () => Promise<T>): Promise<T> {
  const next = queue.then(change);
  queue = next.catch(() => {});
  return next;
}

/** Keeps the step of a change that worked (result not undefined), and hands the result back. */
export function recordStep<T>(result: T, step: Step) {
  if (result === undefined) return result;
  done.push(step);
  done.splice(0, done.length - 50);
  undone = [];
  return result;
}

/** Takes back the last move or deletion; a failed one is dropped, the toast told why. */
export function undoStep() {
  return inTurn(async () => {
    const step = done.pop();
    if (step && (await step.undo()) !== undefined) undone.push(step);
  });
}

export function redoStep() {
  return inTurn(async () => {
    const step = undone.pop();
    if (step && (await step.redo()) !== undefined) done.push(step);
  });
}
