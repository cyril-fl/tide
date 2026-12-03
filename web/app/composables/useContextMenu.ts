import type { ContextMenuItem } from '@nuxt/ui';
import { unrefElement, type MaybeElementRef } from '@vueuse/core';
import type { Directive } from 'vue';

/** What an element's context menu offers, asked when it opens and again as what it reads changes. */
export type MenuFactory = () => ContextMenuItem[][];

// The zones that have a menu, by element. One menu for the whole app (AppContextMenu) opens the innermost zone's:
// with a menu per element, a row's nested in its folder's, a long press, which neither stopped, opened both.
const zones = new WeakMap<Element, MenuFactory>();

function setZone(element: HTMLElement | SVGElement, menu: MenuFactory) {
  zones.set(element, menu);
  // A long press opens this menu on iOS, not Safari's link preview.
  element.style.setProperty('-webkit-touch-callout', 'none');
}

/** Gives the element of a template ref (an element or a component, a NuxtLink) its menu; empty, the browser's shows. */
export function useContextMenu(target: Readonly<Ref<unknown>>, menu: MenuFactory) {
  watchEffect((onCleanup) => {
    const element = unrefElement(target as MaybeElementRef);
    if (!element) return;
    setZone(element, menu);
    onCleanup(() => zones.delete(element));
  });
}

/** The same in a template, where a v-for has no ref per row: v-context-menu="() => items" on a plain element. */
export const contextMenuDirective: Directive<HTMLElement, MenuFactory> = {
  mounted: (element, { value }) => setZone(element, value),
  updated: (element, { value }) => zones.set(element, value),
  unmounted: (element) => zones.delete(element),
};

/** The menu of the innermost zone holding this node, undefined outside any. */
function menuAt(node: EventTarget | null): MenuFactory | undefined {
  let element = node instanceof Element ? node : node instanceof Node ? node.parentElement : null;
  for (; element; element = element.parentElement) {
    const menu = zones.get(element);
    if (menu) return menu;
  }
}

// As Reka's own long press: how long the finger stays, how far it may slip.
const PRESS_DELAY = 700;
const PRESS_SLOP = 10;

/**
 * Opens the menu of the zone under a right click or a long press, through the trigger of the app's one UContextMenu
 * (anchor): Reka draws it at the point, these listeners on the document pick what it offers, a drawer's rows included.
 */
export function useContextMenuHost(anchor: Readonly<Ref<HTMLElement | null>>) {
  const menu = shallowRef<MenuFactory>();
  const items = computed(() => menu.value?.() ?? []);

  // false when no zone has a menu there: the browser's shows.
  function show(target: EventTarget | null, x: number, y: number) {
    const found = menuAt(target);
    if (!found?.().length || !anchor.value) return false;
    menu.value = found;
    // Reka opens on its trigger's contextmenu, at the event's point, after a nextTick: the items are computed by then.
    anchor.value.dispatchEvent(new MouseEvent('contextmenu', { cancelable: true, clientX: x, clientY: y }));
    return true;
  }

  // Bubbling: a listener that took the event first (the editor's link and size menus) keeps it.
  useEventListener(document, 'contextmenu', (event: MouseEvent) => {
    cancelPress();
    if (!event.defaultPrevented && show(event.target, event.clientX, event.clientY)) event.preventDefault();
  });

  // Safari on iOS sends no contextmenu on a long press; Chrome on Android does, before this delay, and it wins.
  let press: { id: number; x: number; y: number; timer: number } | undefined;
  function cancelPress() {
    if (press) window.clearTimeout(press.timer);
    press = undefined;
  }
  const passive = { capture: true, passive: true };
  useEventListener(
    document,
    'pointerdown',
    (event: PointerEvent) => {
      cancelPress();
      if (event.pointerType === 'mouse' || !event.isPrimary) return;
      const { target, clientX: x, clientY: y, pointerId: id } = event;
      const timer = window.setTimeout(() => {
        press = undefined;
        show(target, x, y);
      }, PRESS_DELAY);
      press = { id, x, y, timer };
    },
    passive,
  );
  useEventListener(
    document,
    'pointermove',
    (event: PointerEvent) => {
      if (press?.id === event.pointerId && Math.hypot(event.clientX - press.x, event.clientY - press.y) > PRESS_SLOP)
        cancelPress();
    },
    passive,
  );
  useEventListener(document, ['pointerup', 'pointercancel'], cancelPress, passive);

  return { items };
}
