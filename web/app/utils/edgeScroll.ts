// A pointer this close to a panel's top or bottom edge, or past it, scrolls it: faster the closer, up to SPEED px a frame.
const EDGE = 48;
const SPEED = 16;

/** How far to scroll a panel spanning top to bottom on screen for a pointer at y: negative up, 0 out of the edges. */
export function edgeStep(top: number, bottom: number, y: number) {
  const up = Math.min(EDGE, top + EDGE - y);
  const down = Math.min(EDGE, y - (bottom - EDGE));
  if (down > 0) return Math.ceil((down / EDGE) * SPEED);
  if (up > 0) return -Math.ceil((up / EDGE) * SPEED);
  return 0;
}

/**
 * Scrolls a panel, frame after frame, while a dragging pointer stays at its top or bottom edge: a finger that drags
 * or draws the lasso no longer scrolls the list itself. panel gives the element to scroll for the pointer's place,
 * onScroll runs after each step. move follows the pointer, stop ends it.
 */
export function edgeScroll(panel: (x: number, y: number) => HTMLElement | null | undefined, onScroll = () => {}) {
  let at = { x: 0, y: 0 };
  let frame = 0;
  const step = () => {
    frame = 0;
    const element = panel(at.x, at.y);
    if (!element) return;
    const box = element.getBoundingClientRect();
    const delta = edgeStep(Math.max(box.top, 0), Math.min(box.bottom, window.innerHeight), at.y);
    const before = element.scrollTop;
    if (delta) element.scrollBy(0, delta);
    if (element.scrollTop === before) return; // Out of the edges, or at the end of the list.
    frame = requestAnimationFrame(step);
    onScroll(); // After the next frame is set: an onScroll calling move does not start a second loop.
  };
  return {
    move(x: number, y: number) {
      at = { x, y };
      if (!frame) frame = requestAnimationFrame(step);
    },
    stop() {
      cancelAnimationFrame(frame);
      frame = 0;
    },
  };
}

/** The element under a point that scrolls vertically, if any. */
export function scrollerAt(x: number, y: number) {
  for (let element = document.elementFromPoint(x, y); element; element = element.parentElement) {
    const { overflowY } = getComputedStyle(element);
    if ((overflowY === 'auto' || overflowY === 'scroll') && element.scrollHeight > element.clientHeight)
      return element as HTMLElement;
  }
  return null;
}
