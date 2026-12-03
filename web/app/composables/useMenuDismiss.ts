import type { ShallowRef } from 'vue';

// A non-modal menu lets the clicks around it reach what is under them, as a modal one did not: the click that closes
// it, and the one a long press ends with, which opened the note right after its menu. Both only close or keep the
// menu, while a right click still goes through to open another one.
export function useMenuDismiss(at: ShallowRef<object | null>) {
  let press: { from: object | null; opened?: boolean } | null = null;
  watch(at, (value) => value && press && (press.opened = true), { flush: 'sync' });
  useEventListener(
    window,
    'pointerdown',
    (event: PointerEvent) => {
      const inMenu = (event.target as Element).closest?.('[role="menu"]');
      press = event.button !== 2 && !inMenu ? { from: at.value } : null;
    },
    { capture: true },
  );
  // The mousedown a touch sends on release would move the focus there, which closes the menu it just opened.
  useEventListener(window, 'mousedown', (event) => (press?.from || press?.opened) && event.preventDefault(), {
    capture: true,
  });
  useEventListener(
    window,
    'click',
    (event: MouseEvent) => {
      const from = press?.from;
      const opened = press?.opened;
      press = null;
      if (!from && !opened) return;
      event.preventDefault();
      event.stopPropagation();
      // A tap closes the menu it began on; a long press keeps the one it opened.
      if (from && at.value === from) at.value = null;
    },
    { capture: true },
  );
}
