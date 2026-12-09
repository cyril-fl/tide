// A finger held still on a row for HOLD_MS enters the selection mode, past the menu ItemsMenu opens at 700 ms;
// moving farther than HOLD_SLOP px first is a scroll.
const HOLD_MS = 1200;
const HOLD_SLOP = 8;

/**
 * Click and drag on the empty space around a list, or on the blank part of a row between its title and its date, to
 * select the rows the square touches; ⌘, Ctrl or ⇧ keeps the selection already made. On a touch screen (#245), a
 * finger held on a row enters the selection mode with that row checked and draws the square as it moves on; in the
 * mode, a drag from the checkboxes (`data-check`) adds the rows it touches. The rows carry their id in `data-id`;
 * load reads the items the square covers that are not read yet. The square scrolls the list at its top and bottom
 * edges. Returns the square's style while dragging.
 */
export function useLasso(
  list: Ref<HTMLElement | null>,
  enabled: () => boolean = () => true,
  ids: () => (string | undefined)[] = () => [],
  load: (from: number, to: number) => unknown = () => {},
) {
  const selection = useSelection();
  const selecting = useSelecting();
  const square = ref<Record<string, string> | null>(null);
  let from: { x: number; y: number } | null = null;
  let base: string[] = [];
  // The panel that scrolls: the square starts where the content was, not where the screen was, and follows a scroll.
  const scroller = () => list.value?.closest<HTMLElement>('[data-slot="body"]') ?? null;
  let pointer = { x: 0, y: 0 };
  const edge = edgeScroll(scroller);
  // The last draw: only its pages read draw again.
  let latest = 0;
  // A square drawn from a row ends on a click that must not open the row nor toggle it.
  let drawn = false;
  let hold: { x: number; y: number; timer: ReturnType<typeof setTimeout> } | null = null;
  const cancelHold = () => {
    if (hold) clearTimeout(hold.timer);
    hold = null;
  };
  onBeforeUnmount(cancelHold);

  function begin(x: number, y: number, keep: string[]) {
    from = { x, y: y + (scroller()?.scrollTop ?? 0) };
    pointer = { x, y };
    base = keep;
  }

  // Any new press forgets the click to swallow: a long press on Android ends with no click, and the next tap (Done,
  // out of the list) must go through.
  useEventListener(window, 'pointerdown', () => (drawn = false), { capture: true });

  useEventListener(
    () => list.value?.parentElement,
    'pointerdown',
    (event: PointerEvent) => {
      const target = event.target as HTMLElement;
      if (!enabled() || !event.isPrimary) return;
      cancelHold();
      if (event.pointerType !== 'mouse') return touchDown(event, target);
      if (event.button !== 0) return;
      // A list row (a.row) is the empty space under its own icon, title and dates: they still drag the item.
      if (!target.matches('a.row') && target.closest('li, a, button, input, textarea, [role=button]')) return;
      // A selected row drags the selection from its blank part as well.
      if (selection.value.includes(target.closest<HTMLElement>('li[data-id]')?.dataset.id ?? '')) return;
      begin(
        event.clientX,
        event.clientY,
        selecting.value || event.metaKey || event.ctrlKey || event.shiftKey ? selection.value : [],
      );
      if (!base.length) selection.value = [];
    },
  );

  function touchDown(event: PointerEvent, target: HTMLElement) {
    if (selecting.value) {
      if (target.closest('[data-check]')) begin(event.clientX, event.clientY, selection.value);
      return;
    }
    const id = target.closest<HTMLElement>('li[data-id]')?.dataset.id;
    if (!id) return;
    const [x, y] = [event.clientX, event.clientY];
    hold = {
      x,
      y,
      timer: setTimeout(() => {
        hold = null;
        selection.value = [id];
        begin(x, y, [id]);
        drawn = true; // The click the finger may end with must not uncheck the row.
      }, HOLD_MS),
    };
  }

  function draw() {
    if (!from || !list.value) return;
    const start = from.y - (scroller()?.scrollTop ?? 0);
    const left = Math.min(from.x, pointer.x);
    const top = Math.min(start, pointer.y);
    const right = Math.max(from.x, pointer.x);
    const bottom = Math.max(start, pointer.y);
    if (!square.value && right - left < 4 && bottom - top < 4) return;
    square.value = { left: `${left}px`, top: `${top}px`, width: `${right - left}px`, height: `${bottom - top}px` };
    edge.move(pointer.x, pointer.y);
    const all = ids();
    const hit = hitIndexes({ left, top, right, bottom }, all.length);
    const keep = base;
    const pick = (now: (string | undefined)[]) =>
      (selection.value = [...new Set([...keep, ...hit.flatMap((i) => now[i] ?? [])])]);
    pick(all);
    const run = ++latest;
    const missing = hit.filter((i) => !all[i]);
    if (!missing.length) return;
    // Let go before the pages came, the square's last rows are still added.
    void Promise.resolve(load(missing[0]!, missing.at(-1)!)).then(() => {
      const now = ids();
      if (run !== latest || !missing.some((i) => now[i])) return;
      if (from) draw();
      else pick(now);
    });
  }

  useEventListener(window, 'pointermove', (event: PointerEvent) => {
    if (hold && Math.hypot(event.clientX - hold.x, event.clientY - hold.y) > HOLD_SLOP) cancelHold();
    pointer = { x: event.clientX, y: event.clientY };
    draw();
  });
  useEventListener(scroller, 'scroll', draw, { passive: true });

  const stop = () => {
    cancelHold();
    edge.stop();
    drawn ||= !!square.value;
    from = null;
    square.value = null;
  };
  useEventListener(window, 'pointerup', stop);
  useEventListener(window, 'pointercancel', stop);
  // No text selected under the square, and no drag of the row the square starts on.
  useEventListener(document, 'selectstart', (event) => from && event.preventDefault());
  useEventListener(document, 'mousedown', (event) => from && event.preventDefault(), { capture: true });
  // A finger drawing the square does not scroll the list: the square scrolls it at the edges. Always there: Chrome
  // decides at touchstart whether a touch can be cancelled, a listener added later (on the hold) is ignored, the page
  // scrolls and the pointer is cancelled. liftOnMove's touch drag (useDragDrop) relies on it as well.
  useEventListener(document, 'touchmove', (event) => from && event.preventDefault(), { passive: false });
  useEventListener(
    window,
    'click',
    (event) => {
      if (!drawn) return;
      drawn = false;
      event.preventDefault();
      event.stopPropagation();
    },
    { capture: true },
  );

  // A virtual list renders only the rows in sight: the others are placed from the first rendered ones (`data-index`),
  // rows and tiles all of one size, so a row scrolled away or never rendered under the square is hit as well.
  function hitIndexes(square: { left: number; top: number; right: number; bottom: number }, count: number) {
    const rendered = [...list.value!.querySelectorAll<HTMLElement>('li[data-index]')];
    if (!rendered.length) return [];
    const boxes = rendered.map((li) => li.getBoundingClientRect());
    const first = boxes[0]!;
    const index = Number(rendered[0]!.dataset.index);
    const columns = boxes.filter((box) => box.top === first.top).length;
    const rowStep = boxes.find((box) => box.top > first.top)?.top ?? first.bottom;
    const columnStep = columns > 1 ? boxes[1]!.left - first.left : 0;
    const hit: number[] = [];
    // Every index, read or not: an item not read yet is a hole, which filter would skip.
    for (let i = 0; i < count; i++) {
      const top = first.top + (Math.floor(i / columns) - Math.floor(index / columns)) * (rowStep - first.top);
      const left = first.left + ((i % columns) - (index % columns)) * columnStep;
      if (
        left < square.right &&
        left + first.width > square.left &&
        top < square.bottom &&
        top + first.height > square.top
      )
        hit.push(i);
    }
    return hit;
  }

  return square;
}
