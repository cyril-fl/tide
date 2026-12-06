// A finger held still on a square for PRESS_MS presses it; moving farther than PRESS_SLOP px is a drag.
const PRESS_MS = 500;
const PRESS_SLOP = 8;

/**
 * A finger hovers nothing: a long press on a square of the graph shows it as the pointer would (pressed), until
 * clear(). keyUnder: the square under the finger, if any. A mouse or a pen never presses.
 */
export function useGraphPress(keyUnder: (event: PointerEvent) => string | null) {
  const pressed = ref<string | null>(null);
  let press: { x: number; y: number; key: string; timer: ReturnType<typeof setTimeout> } | null = null;
  let justPressed = false; // the click a long press may end with opens nothing

  function cancel() {
    if (press) clearTimeout(press.timer);
    press = null;
  }
  function fire() {
    if (!press) return;
    pressed.value = press.key;
    justPressed = true;
    cancel();
  }
  useEventListener(window, 'pointerup', cancel);
  useEventListener(window, 'pointercancel', cancel);
  onBeforeUnmount(cancel);

  function down(event: PointerEvent) {
    cancel();
    justPressed = false;
    if (event.pointerType !== 'touch' || !event.isPrimary) return;
    const key = keyUnder(event);
    if (key) press = { x: event.clientX, y: event.clientY, key, timer: setTimeout(fire, PRESS_MS) };
  }
  function move(event: PointerEvent) {
    if (press && Math.hypot(event.clientX - press.x, event.clientY - press.y) > PRESS_SLOP) cancel();
  }
  // The browser's own long press (a link's menu on Android, its preview on iOS) would cut the finger's: it presses now.
  function contextMenu(event: MouseEvent) {
    if (!press && !justPressed) return;
    event.preventDefault();
    fire();
  }
  /** Swallows the click that ends a long press; true if it did. */
  function swallowClick(event: MouseEvent) {
    if (!justPressed) return false;
    justPressed = false;
    event.preventDefault();
    event.stopPropagation();
    return true;
  }

  return { pressed, clear: () => (pressed.value = null), down, move, contextMenu, swallowClick };
}
