import { draggable, dropTargetForElements } from '@atlaskit/pragmatic-drag-and-drop/element/adapter';
import { unrefElement, type MaybeElementRef } from '@vueuse/core';
import type { Item } from '~/types/items';

// A template ref: an element, or a component such as NuxtLink.
type Target = Readonly<Ref<unknown>>;

function elementOf(target: Target) {
  return unrefElement(target as MaybeElementRef) as HTMLElement | null | undefined;
}

// A finger drags by the app's own touch drag (liftOnMove), not the browser's: the native one starts on the long press
// that opens the menu, and never in Chrome's phone mode.
let pointer = 'mouse';
if (import.meta.client) {
  window.addEventListener('pointerdown', (event) => (pointer = event.pointerType), { capture: true, passive: true });
}

// What the touch drag needs of the elements the pointer drags and drops on.
const touchSources = new WeakMap<Element, () => DragData>();
const touchTargets = new WeakMap<
  Element,
  { accepts: (data: DragData, source: Element) => boolean; over: Ref<boolean>; drop: (data: DragData) => void }
>();
const LIFT_SLOP = 8; // As useLasso's HOLD_SLOP: the move that lifts the row is the one that cancels the hold.

/** Lets an element be dragged as this item, with the rest of the selection when it is part of it. */
export function useDragItem(target: Target, item: () => Item) {
  const selection = useSelection(); // Here, in setup: useRoute does not work during a drag.
  watchEffect((onCleanup) => {
    const element = elementOf(target);
    if (!element) return;
    const data = () => {
      const ids = selection.value.includes(item().id) ? selection.value : [item().id];
      return { itemId: item().id, itemIds: ids, parentId: item().parent_id ?? null };
    };
    touchSources.set(element, data);
    onCleanup(() => touchSources.delete(element));
    onCleanup(draggable({ element, canDrag: () => pointer !== 'touch', getInitialData: data }));
  });
}

/**
 * After the long press that opened a row's menu (ItemsMenu, #245), the finger moving on lifts the row, or the selection
 * it is part of, as the mouse drags it: onLift closes the menu, a copy of the row follows the finger, and the folder
 * it is let go on (useDropFolder) gets the items. Returns what disarms it, for a menu closed otherwise.
 */
export function liftOnMove(down: PointerEvent, onLift: () => void) {
  let source = down.target as Element | null;
  while (source && !touchSources.has(source)) source = source.parentElement;
  if (!source) return () => {};
  const element = source;
  // From the long press on, the finger no longer scrolls the list: it drags or stays.
  const still = (event: TouchEvent) => event.preventDefault();
  const end = () => {
    window.removeEventListener('pointermove', move);
    window.removeEventListener('pointerup', end);
    window.removeEventListener('pointercancel', end);
    document.removeEventListener('touchmove', still);
  };
  const move = (event: PointerEvent) => {
    if (event.pointerId !== down.pointerId) return;
    if (Math.hypot(event.clientX - down.clientX, event.clientY - down.clientY) <= LIFT_SLOP) return;
    end();
    onLift();
    touchDrag(element, touchSources.get(element)!(), down, event);
  };
  window.addEventListener('pointermove', move);
  window.addEventListener('pointerup', end);
  window.addEventListener('pointercancel', end);
  document.addEventListener('touchmove', still, { passive: false });
  return end;
}

function touchDrag(source: Element, data: DragData, down: PointerEvent, first: PointerEvent) {
  const rect = source.getBoundingClientRect();
  const ghost = source.cloneNode(true) as HTMLElement;
  ghost.removeAttribute('id');
  ghost.className += ' pointer-events-none fixed z-50 m-0 list-none rounded-md bg-default opacity-90 shadow-lg';
  Object.assign(ghost.style, { left: `${rect.left}px`, top: `${rect.top}px`, width: `${rect.width}px` });
  const count = (data.itemIds as string[]).length;
  if (count > 1) {
    const badge = document.createElement('span');
    badge.className =
      'absolute -top-2 -right-2 rounded-full bg-primary px-2 text-xs font-medium text-inverted tabular-nums';
    badge.textContent = String(count);
    ghost.append(badge);
  }
  document.body.append(ghost);

  type Target = NonNullable<ReturnType<typeof touchTargets.get>>;
  let over: Target | undefined;
  let last = first;
  // The list under the finger scrolls at its edges, the folder now under it lit.
  const edge = edgeScroll(scrollerAt, () => hover(last));
  // The innermost folder under the finger that takes the items, as the mouse's drop targets.
  const hover = (event: PointerEvent) => {
    last = event;
    edge.move(event.clientX, event.clientY);
    ghost.style.transform = `translate(${event.clientX - down.clientX}px, ${event.clientY - down.clientY}px)`;
    let element = document.elementFromPoint(event.clientX, event.clientY);
    let target: Target | undefined;
    for (; element && !target; element = element.parentElement) {
      const entry = touchTargets.get(element);
      if (entry?.accepts(data, source)) target = entry;
    }
    if (target === over) return;
    if (over) over.over.value = false;
    over = target;
    if (over) over.over.value = true;
  };
  const still = (event: TouchEvent) => event.preventDefault();
  // A finger let go after a long press may still click the row under it.
  const noClick = (event: MouseEvent) => {
    event.preventDefault();
    event.stopPropagation();
  };
  const finish = (event: PointerEvent) => {
    window.removeEventListener('pointermove', hover);
    window.removeEventListener('pointerup', finish);
    window.removeEventListener('pointercancel', finish);
    document.removeEventListener('touchmove', still);
    edge.stop();
    ghost.remove();
    if (over) over.over.value = false;
    if (over && event.type === 'pointerup') over.drop(data);
    window.addEventListener('click', noClick, { capture: true, once: true });
    setTimeout(() => window.removeEventListener('click', noClick, { capture: true }), 400);
  };
  window.addEventListener('pointermove', hover);
  window.addEventListener('pointerup', finish);
  window.addEventListener('pointercancel', finish);
  document.addEventListener('touchmove', still, { passive: false });
  hover(first);
}

/** Lets an element be dragged to reorder a list (saved searches): carries only its own id. */
export function useReorderItem(target: Target, id: () => string) {
  watchEffect((onCleanup) => {
    const element = elementOf(target);
    if (!element) return;
    onCleanup(draggable({ element, getInitialData: () => ({ reorderId: id() }) }));
  });
}

/** Drops a reordered element on this one: onDrop gets the dragged id and this row's id, in that order. */
export function useDropReorder(
  target: Target,
  id: () => string,
  onDrop: (draggedId: string, targetId: string) => void,
) {
  const isOver = ref(false);

  watchEffect((onCleanup) => {
    const element = elementOf(target);
    if (!element) return;
    onCleanup(
      dropTargetForElements({
        element,
        canDrop: ({ source }) => typeof source.data.reorderId === 'string',
        onDragEnter: () => (isOver.value = true),
        onDragLeave: () => (isOver.value = false),
        onDrop: ({ source }) => {
          isOver.value = false;
          onDrop(source.data.reorderId as string, id());
        },
      }),
    );
  });

  return isOver;
}

/** Moves what is dropped on an element into this folder, null being the root. */
export function useDropFolder(target: Target, folderId: () => string | null) {
  const { moveItem } = useItems();
  const isOver = ref(false);

  watchEffect((onCleanup) => {
    const element = elementOf(target);
    if (!element) return;
    // contains: a folder of the tree cannot go into itself or a subfolder rendered inside it.
    const accepts = (data: DragData, source: Element) => canDropInto(data, folderId()) && !source.contains(element);
    const drop = (data: DragData) => moveItem(data.itemIds as string[], folderId(), data.parentId as string | null);
    touchTargets.set(element, { accepts, over: isOver, drop });
    onCleanup(() => touchTargets.delete(element));
    onCleanup(
      dropTargetForElements({
        element,
        canDrop: ({ source }) => accepts(source.data, source.element),
        // Targets nest (a folder row inside the panel of its parent): only the innermost one reacts.
        onDropTargetChange: ({ location, self }) => {
          isOver.value = location.current.dropTargets[0]?.element === self.element;
        },
        onDragLeave: () => {
          isOver.value = false;
        },
        onDrop: ({ source, location, self }) => {
          isOver.value = false;
          if (location.current.dropTargets[0]?.element !== self.element) return;
          drop(source.data);
        },
      }),
    );
  });

  return isOver;
}
