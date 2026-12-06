<script setup lang="ts">
import type { DropdownMenuItem } from '@nuxt/ui';
import { findParentNode, type ChainedCommands } from '@tiptap/core';
import { CellSelection, TableMap } from '@tiptap/pm/tables';
import type { Node } from '@tiptap/pm/model';
import type { Editor } from '@tiptap/vue-3';

// The handles of the table the cursor is in: one over each column, one beside each row, the table's trash in the corner.
// Rows and columns are added or removed only from them, never from the text of a cell.
const props = defineProps<{ editor: Editor }>();

const { icons } = useIcons();
const { t } = useI18n();

interface Spot {
  left: number;
  top: number;
}
const table = shallowRef<{
  pos: number;
  node: Node;
  corner: Spot;
  columns: (Spot | null)[];
  rows: (Spot | null)[];
} | null>(null);

// Fixed positions, read from the drawn table: what its scroll box hides is left out.
function place() {
  const { state, view } = props.editor;
  const found = view.editable ? findParentNode((node) => node.type.name === 'table')(state.selection) : undefined;
  const dom = found && (view.nodeDOM(found.pos) as HTMLElement | null);
  const el = dom instanceof HTMLTableElement ? dom : dom?.querySelector('table');
  const box = view.dom.closest('[data-slot="content"]')?.getBoundingClientRect();
  if (!found || !el || !box) return (table.value = null);
  const wrapper = el.parentElement!.getBoundingClientRect();
  const rect = el.getBoundingClientRect();
  const seen = (spot: Spot) => spot.top >= box.top && spot.top <= box.bottom;
  const columns = [...(el.rows[0]?.cells ?? [])].map((cell) => {
    const r = cell.getBoundingClientRect();
    return { left: r.left + r.width / 2, top: rect.top - 14 };
  });
  const rows = [...el.rows].map((row) => {
    const r = row.getBoundingClientRect();
    return { left: rect.left - 16, top: r.top + r.height / 2 };
  });
  table.value = {
    pos: found.pos,
    node: found.node,
    corner: { left: rect.left - 16, top: rect.top - 14 },
    columns: columns.map((spot) =>
      seen(spot) && spot.left >= wrapper.left && spot.left <= wrapper.right ? spot : null,
    ),
    rows: rows.map((spot) => (seen(spot) ? spot : null)),
  };
}

watch(
  () => props.editor,
  (editor, _, onCleanup) => {
    editor.on('transaction', place);
    onCleanup(() => editor.off('transaction', place));
    place();
  },
  { immediate: true },
);
useEventListener(window, 'scroll', place, { capture: true, passive: true });
useEventListener(window, 'resize', place, { passive: true });

const menu = shallowRef<(Spot & { items: DropdownMenuItem[][] }) | null>(null);
const menuOpen = computed({ get: () => !!menu.value, set: (open) => !open && (menu.value = null) });

function run(command: (chain: ChainedCommands) => ChainedCommands) {
  return () => command(props.editor.chain().focus()).run();
}

// Selects the whole column or row, so the menu shows what it acts on, then opens it.
function open(kind: 'column' | 'row', index: number, spot: Spot) {
  if (!table.value) return;
  const { pos, node } = table.value;
  const map = TableMap.get(node);
  const cell = props.editor.state.doc.resolve(pos + 1 + map.map[kind === 'column' ? index : index * map.width]!);
  const selection = kind === 'column' ? CellSelection.colSelection(cell) : CellSelection.rowSelection(cell);
  props.editor.view.dispatch(props.editor.state.tr.setSelection(selection));
  // Markdown wants the header row first: nothing goes above it, and it stays.
  const header = kind === 'row' && index === 0;
  const add: DropdownMenuItem[] =
    kind === 'column'
      ? [
          {
            label: t('note.tableColumnBefore'),
            icon: icons.tableColumnBefore,
            onSelect: run((c) => c.addColumnBefore()),
          },
          { label: t('note.tableColumnAfter'), icon: icons.tableColumnAfter, onSelect: run((c) => c.addColumnAfter()) },
        ]
      : [
          ...(header
            ? []
            : [
                { label: t('note.tableRowBefore'), icon: icons.tableRowBefore, onSelect: run((c) => c.addRowBefore()) },
              ]),
          { label: t('note.tableRowAfter'), icon: icons.tableRowAfter, onSelect: run((c) => c.addRowAfter()) },
        ];
  const remove: DropdownMenuItem = {
    label: t(kind === 'column' ? 'note.tableDeleteColumn' : 'note.tableDeleteRow'),
    icon: icons.delete,
    color: 'error',
    onSelect: run((c) => (kind === 'column' ? c.deleteColumn() : c.deleteRow())),
  };
  menu.value = { ...spot, items: header ? [add] : [add, [remove]] };
}
</script>

<template>
  <template v-if="table">
    <!-- mousedown.prevent: the editor keeps its focus and the selection its place. -->
    <UButton
      :icon="icons.delete"
      color="neutral"
      variant="ghost"
      size="xs"
      :aria-label="t('note.tableDelete')"
      class="fixed z-10 -translate-1/2"
      :style="{ left: `${table.corner.left}px`, top: `${table.corner.top}px` }"
      @mousedown.prevent
      @click="run((c) => c.deleteTable())()"
    />
    <template v-for="(spot, index) in table.columns" :key="`c${index}`">
      <UButton
        v-if="spot"
        :icon="icons.tableColumnHandle"
        color="neutral"
        variant="ghost"
        size="xs"
        :aria-label="t('note.tableColumn', { n: index + 1 })"
        class="fixed z-10 -translate-1/2"
        :style="{ left: `${spot.left}px`, top: `${spot.top}px` }"
        @mousedown.prevent
        @click="open('column', index, spot)"
      />
    </template>
    <template v-for="(spot, index) in table.rows" :key="`r${index}`">
      <UButton
        v-if="spot"
        :icon="icons.tableRowHandle"
        color="neutral"
        variant="ghost"
        size="xs"
        :aria-label="t('note.tableRow', { n: index + 1 })"
        class="fixed z-10 -translate-1/2"
        :style="{ left: `${spot.left}px`, top: `${spot.top}px` }"
        @mousedown.prevent
        @click="open('row', index, spot)"
      />
    </template>
  </template>
  <UDropdownMenu
    v-model:open="menuOpen"
    :items="menu?.items"
    :content="{ align: 'start', onCloseAutoFocus: (event: Event) => event.preventDefault() }"
  >
    <span class="fixed size-0" :style="{ left: `${menu?.left}px`, top: `${(menu?.top ?? 0) + 12}px` }" />
  </UDropdownMenu>
</template>
