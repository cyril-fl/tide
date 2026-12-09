<script setup lang="ts">
import type { Item } from '~/types/items';

// Every list of folders and notes (a folder, a tag, a search, a smart folder, the related notes): the same rows, drag,
// right click, and with `selectable`, ⌘-click (Ctrl elsewhere) to add or take out an item, ⇧-click for a range, the
// lasso, ⌘A, Delete; SelectionBar acts on the selection. A plain click opens the item, or checks it while a selection
// is made (useSelecting).
type Row = Pick<Item, 'id' | 'title'> &
  Partial<Pick<Item, 'kind' | 'readonly' | 'created_at' | 'updated_at'>> & { path?: string; snippet?: string };

const props = defineProps<{
  // A hole stands for an item of a page not read yet.
  items: (Row | undefined)[];
  grid?: boolean;
  /** Reads the items from one index to another: a list read by pages renders only the rows in sight. */
  load?: (from: number, to: number) => unknown;
  selectable?: boolean;
  /** The creation and the last change apart, under FolderView's headers. */
  columns?: boolean;
  /** The items carry no dates (a smart folder's): their tiles have one line under the square. */
  undated?: boolean;
  /** Something above the list grows or shrinks (useVirtualRows). */
  moved?: () => unknown;
}>();

const kindOf = (row: Row) => row.kind ?? 'note';

const selection = useSelection();
const selecting = useSelecting();
const preview = usePreview();
const selectedIds = computed(() => new Set(selection.value));
// One thing lit at a time: while a selection is made, the note shown in the preview stays readable but not lit.
const previewed = computed(() => (preview.active.value && !selection.value.length ? preview.shown.value : undefined));
// Where a ⇧-click range starts: the last ⌘-click while a selection is made, else the note shown in the preview.
let anchor = -1;
watch(selection, (ids) => !ids.length && (anchor = -1));

async function select(event: MouseEvent, index: number) {
  const item = props.items[index];
  const modified = event.metaKey || event.ctrlKey || event.shiftKey;
  if (!props.selectable || !item || (!modified && !selecting.value)) return;
  event.preventDefault();
  event.stopPropagation(); // The link under it must not open.
  if (anchor < 0 && preview.active.value) anchor = props.items.findIndex((row) => row?.id === preview.shown.value);
  if (event.shiftKey && anchor >= 0) {
    const from = anchor; // The range reads its pages not read yet first.
    await props.load?.(Math.min(from, index), Math.max(from, index));
    selection.value = selectRange(
      selection.value,
      props.items.map((item) => item?.id),
      from,
      index,
    );
    return;
  }
  selection.value = toggleSelected(selection.value, item.id);
  anchor = index;
}

const { removeItems } = useItems();
async function removeSelection() {
  const ids = new Set(selection.value);
  await removeItems(
    props.items.flatMap((item) => (item && ids.has(item.id) ? [{ id: item.id, kind: kindOf(item) }] : [])),
  );
  selection.value = [];
}

// ⌘A selects every item of the list, reading the pages not read yet; again, it unselects them. Not while typing in a
// field: defineShortcuts skips them unless asked.
const { key } = useShortcuts();
if (props.selectable) {
  // Not the Escape that closes a menu (the selection's, a row's): the selection stays.
  onKeyStroke('Escape', (event) => {
    if (!(event.target as Element | null)?.closest?.('[role=menu]')) selection.value = [];
  });
  defineShortcuts({
    [key('selectAll')]: async () => {
      if (props.items.length && selection.value.length === props.items.length) return (selection.value = []);
      await props.load?.(0, props.items.length - 1);
      selection.value = props.items.flatMap((item) => (item ? [item.id] : []));
    },
    delete: () => selection.value.length && removeSelection(),
    backspace: () => selection.value.length && removeSelection(),
  });
}

// A row is h-8, a tile has two text-xs lines under its square (its title, its date), one when undated.
const list = useTemplateRef('list');
const lasso = useLasso(
  list,
  () => !!props.selectable,
  () => props.items.map((item) => item?.id),
  (from, to) => props.load?.(from, to),
);
const rows = useVirtualRows(
  list,
  () => (props.load ? props.items.length : 0),
  () => !!props.grid,
  { row: 32, caption: props.undated ? 16 : 32 },
  props.moved,
);
const visible = computed(() => {
  // Not paged, as the related notes: short, rendered whole.
  if (!props.load) return { start: 0, items: props.items, before: 0, after: 0 };
  return { ...rows.value, items: props.items.slice(rows.value.start, rows.value.end) };
});
// The rows in sight that are not read yet come by pages.
watchEffect(() => props.load?.(visible.value.start, visible.value.start + visible.value.items.length - 1));
</script>

<template>
  <div v-if="lasso" class="pointer-events-none fixed z-50 border border-primary/60 bg-primary/10" :style="lasso" />
  <ul
    ref="list"
    :class="{ mosaic: grid }"
    :style="{ paddingTop: `${visible.before}px`, paddingBottom: `${visible.after}px` }"
  >
    <li
      v-for="(item, index) in visible.items"
      :key="item?.id ?? visible.start + index"
      class="min-w-0"
      :data-id="item?.id"
      :data-index="visible.start + index"
      @click.capture="select($event, visible.start + index)"
    >
      <ItemCard
        v-if="item && grid"
        :item="{ ...item, kind: kindOf(item), created_at: item.created_at ?? '' } as Item"
        :text="item.snippet"
        :selected="selectedIds.has(item.id)"
        :previewed="previewed === item.id"
        :checkable="selectable && selecting"
      />
      <ItemRow
        v-else-if="item"
        :item="{ ...item, kind: kindOf(item), created_at: item.created_at ?? '' } as Item"
        :columns="columns"
        :detail="item.snippet || item.path"
        :selected="selectedIds.has(item.id)"
        :previewed="previewed === item.id"
        :checkable="selectable && selecting"
      />
      <!-- A tile is a square, then gap-2 and its lines of text. -->
      <USkeleton v-else :class="grid ? `${undated ? 'mb-6' : 'mb-10'} aspect-square` : 'h-8'" />
    </li>
  </ul>
</template>
