import type { ShallowRef } from 'vue';

// A non-modal menu lets the click that closes it reach what is under it: a tap beside the menu would open that note.
// This click only closes the menu, as a modal one did, while a right click still goes through to open another one.
export function useMenuDismiss(at: ShallowRef<object | null>) {
  let openAt: object | null = null;
  useEventListener(
    window,
    'pointerdown',
    (event: PointerEvent) => {
      const inMenu = (event.target as Element).closest?.('[role="menu"]');
      openAt = at.value && event.button !== 2 && !inMenu ? at.value : null;
    },
    { capture: true },
  );
  useEventListener(
    window,
    'click',
    (event: MouseEvent) => {
      if (!openAt) return;
      event.preventDefault();
      event.stopPropagation();
      // A long press in between opened another menu: that one stays.
      if (at.value === openAt) at.value = null;
      openAt = null;
    },
    { capture: true },
  );
}
