<script setup lang="ts">
import type { ContextMenuItem } from '@nuxt/ui';
import type { MenuItem } from '~/composables/useItems';

// The one context menu of a list's panel, opened where it was asked, as the editor's link menu: the item's under the
// pointer (ItemList's rows carry data-id), else the background's, else none and the browser shows its own.
// selectable: on an item of a selection of several, or checked in the selection mode (useSelecting), the menu acts on
// the whole selection.
type Row = Omit<MenuItem, 'kind'> & Partial<Pick<MenuItem, 'kind'>>;
const props = defineProps<{
  items: (Row | undefined)[];
  background?: ContextMenuItem[][];
  selectable?: boolean;
}>();

const selection = useSelection();
const selecting = useSelecting();

const { itemMenu, selectionMenu } = useItemMenus();
const at = shallowRef<{ items: ContextMenuItem[][]; left: number; top: number } | null>(null);
const open = computed({ get: () => !!at.value, set: (value) => !value && (at.value = null) });
useMenuDismiss(at);

function show(event: MouseEvent | PointerEvent) {
  const id = (event.target as Element).closest<HTMLElement>('[data-id]')?.dataset.id;
  const row = id ? props.items.find((item) => item?.id === id) : undefined;
  const items = row ? rowMenu(row) : (props.background ?? []);
  if (!items.length) return;
  event.preventDefault();
  at.value = { items, left: event.clientX, top: event.clientY };
}
function rowMenu(row: Row) {
  const ids = new Set(selection.value);
  if (props.selectable && ids.has(row.id) && (ids.size > 1 || selecting.value)) {
    const items = props.items.flatMap((item) =>
      item && ids.has(item.id) ? [{ ...item, kind: item.kind ?? 'note' }] : [],
    );
    return selectionMenu(items, () => {
      selection.value = [];
      selecting.value = false;
    });
  }
  return itemMenu({ ...row, kind: row.kind ?? 'note' });
}
// A finger held on past the menu enters the selection mode (useLasso): the menu gives way.
watch(selecting, (on) => on && (at.value = null));
// Safari on iOS sends no contextmenu on a long press. The finger moving on from there drags the row: the menu gives way.
// A menu closed otherwise (the selection mode past it, a tap) no longer lifts: the finger then draws the lasso.
let unlift = () => {};
watch(open, (on) => !on && unlift());
onLongPress(
  useTemplateRef('panel'),
  (event) => {
    if (event.pointerType === 'mouse') return;
    show(event);
    unlift = liftOnMove(event, () => (at.value = null));
  },
  { delay: 700 },
);
</script>

<template>
  <!-- No callout of iOS over a long-pressed link: the menu takes its place. -->
  <div ref="panel" class="contents [-webkit-touch-callout:none]" @contextmenu="show">
    <slot />
  </div>
  <!-- Not modal: modal keeps the body on pointer-events none while open, so the next right click missed the
       panel and Safari showed its own menu, every other one. -->
  <!-- A menu asked elsewhere closes this one and opens there: moved, it stayed where it was on a touch screen. -->
  <UDropdownMenu
    :key="`${at?.left},${at?.top}`"
    v-model:open="open"
    :items="at?.items"
    :modal="false"
    :content="{ align: 'start' }"
  >
    <span class="fixed size-0" :style="{ left: `${at?.left}px`, top: `${at?.top}px` }" />
  </UDropdownMenu>
</template>
