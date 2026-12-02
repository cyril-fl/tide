import type { ShallowRef } from 'vue';
import type { NotesGraph } from '~/types/items';

type Note = NotesGraph['notes'][number];
type Point = { x: number; y: number };

/**
 * The zoom and the place of the graph in its view: the wheel, a drag of the background, a pinch of two fingers. A
 * square of the grid is step px wide on screen; leave: the pointer let go of the squares (a zoom, a drag).
 */
export function useGraphViewport(
  view: Readonly<ShallowRef<HTMLElement | null>>,
  { notes, step: STEP, mini, leave }: { notes: () => Note[]; step: number; mini: () => boolean; leave: () => void },
) {
  const { width, height } = useElementSize(view);
  // 25 %: the whole map in a few squares. Below, nothing more to see.
  const MIN_LEVEL = -2;
  // Deep enough for the fullest square to hold two notes at most, no deeper: 400 % to 3200 %.
  const MAX_LEVEL = 5;
  const maxLevel = computed(() => {
    for (let step = 2; step < MAX_LEVEL; step++) {
      const span = {
        w: (STEP * 100) / (width.value * 2 ** step || 1),
        h: (STEP * 100) / (height.value * 2 ** step || 1),
      };
      if ([...binNotes(notes(), span.w, span.h).values()].every((list) => list.length <= 2)) return step;
    }
    return MAX_LEVEL;
  });
  const level = ref(0);
  const offset = ref({ x: 0, y: 0 });
  const scale = computed(() => 2 ** level.value);

  // The server lays the notes out in % of the view; a note's place in px from the view's corner, and back.
  const toScreen = (x: number, y: number) => ({
    x: ((50 + (x - 50) * scale.value) / 100) * width.value + offset.value.x,
    y: ((50 + (y - 50) * scale.value) / 100) * height.value + offset.value.y,
  });
  const toMap = (sx: number, sy: number) => ({
    x: (((sx - offset.value.x) / width.value) * 100 - 50) / scale.value + 50,
    y: (((sy - offset.value.y) / height.value) * 100 - 50) / scale.value + 50,
  });

  /** Zooms to a level, keeping the point under (x, y) — in px from the view's corner, its center by default — in place. */
  function zoomTo(next: number, x = width.value / 2, y = height.value / 2) {
    next = Math.min(Math.max(next, MIN_LEVEL), maxLevel.value);
    if (next === level.value) return;
    const point = toMap(x, y);
    level.value = next;
    const now = toScreen(point.x, point.y);
    offset.value = { x: offset.value.x + x - now.x, y: offset.value.y + y - now.y };
    leave();
  }

  function recenter() {
    level.value = 0;
    offset.value = { x: 0, y: 0 };
  }

  // The wheel, and a trackpad pinch (a wheel with ctrlKey for the browser), a step of zoom per notch: squares split or
  // merge, no in-between. passive: false keeps the page from scrolling. mini: only ⌘/Ctrl + wheel or a pinch zooms.
  let wheel = 0;
  useEventListener(
    view,
    'wheel',
    (event: WheelEvent) => {
      if (mini() && !event.ctrlKey && !event.metaKey) return;
      event.preventDefault();
      wheel += event.deltaY * (event.ctrlKey ? 1 : 0.25);
      if (Math.abs(wheel) < 40) return;
      const rect = view.value!.getBoundingClientRect();
      zoomTo(level.value - Math.sign(wheel), event.clientX - rect.left, event.clientY - rect.top);
      wheel = 0;
    },
    { passive: false },
  );

  // Drag the background to move around the graph; pinch with two fingers to zoom (a touch screen sends no wheel).
  let drag: { x: number; y: number; from: Point } | null = null;
  let moved = false;
  const fingers = new Map<number, Point>();
  let pinch: number | null = null; // the distance between the fingers at the last step of zoom
  const spread = () => {
    const [a, b] = [...fingers.values()] as [Point, Point];
    return Math.hypot(a.x - b.x, a.y - b.y);
  };
  // A pinch opening or closing by half again takes a step of zoom.
  const PINCH_STEP = 1.5;

  function startDrag(event: PointerEvent) {
    if (event.button !== 0) return;
    fingers.set(event.pointerId, { x: event.clientX, y: event.clientY });
    if (fingers.size === 2) {
      drag = null;
      pinch = spread();
      moved = true; // the fingers lifting must not open a square
      return;
    }
    drag = { x: event.clientX, y: event.clientY, from: offset.value };
    moved = false;
  }

  useEventListener(window, 'pointermove', (event: PointerEvent) => {
    if (fingers.has(event.pointerId)) fingers.set(event.pointerId, { x: event.clientX, y: event.clientY });
    if (pinch !== null && fingers.size === 2) {
      const distance = spread();
      const ratio = distance / pinch;
      if (ratio > PINCH_STEP || ratio < 1 / PINCH_STEP) {
        const rect = view.value!.getBoundingClientRect();
        const [a, b] = [...fingers.values()] as [Point, Point];
        zoomTo(level.value + (ratio > 1 ? 1 : -1), (a.x + b.x) / 2 - rect.left, (a.y + b.y) / 2 - rect.top);
        pinch = distance;
      }
      return;
    }
    if (!drag) return;
    const dx = event.clientX - drag.x;
    const dy = event.clientY - drag.y;
    if (Math.hypot(dx, dy) > 3) moved = true;
    offset.value = { x: drag.from.x + dx, y: drag.from.y + dy };
    if (moved) leave();
  });
  function lift(event: PointerEvent) {
    fingers.delete(event.pointerId);
    if (fingers.size < 2) pinch = null;
    drag = null;
  }
  useEventListener(window, 'pointerup', lift);
  useEventListener(window, 'pointercancel', lift);

  // A drag that ends on a square must not open it.
  function swallowClickAfterDrag(event: MouseEvent) {
    if (!moved) return;
    event.preventDefault();
    event.stopPropagation();
    moved = false;
  }

  return {
    width,
    height,
    level,
    scale,
    minLevel: MIN_LEVEL,
    maxLevel,
    toScreen,
    zoomTo,
    recenter,
    startDrag,
    dragging: () => !!drag,
    swallowClickAfterDrag,
  };
}
