<script setup lang="ts">
import type { DropdownMenuItem } from '@nuxt/ui';
import { findParentNode, type ChainedCommands } from '@tiptap/core';
import { CellSelection, TableMap, moveTableColumn, moveTableRow } from '@tiptap/pm/tables';
import type { Node } from '@tiptap/pm/model';
import type { Transaction } from '@tiptap/pm/state';
import type { Editor } from '@tiptap/vue-3';

// The handles of the table the cursor is in: one over each column, one beside each row, the table's trash in the corner.
// Rows and columns are added, removed or dragged elsewhere only from them, never from the text of a cell.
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
  // The table's box and the borders between its columns and rows, where a dragged one can land.
  rect: DOMRect;
  columnEdges: number[];
  rowEdges: number[];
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
  const cells = [...(el.rows[0]?.cells ?? [])].map((cell) => cell.getBoundingClientRect());
  const lines = [...el.rows].map((row) => row.getBoundingClientRect());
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
    rect,
    columnEdges: [rect.left, ...cells.map((r) => r.right)],
    rowEdges: [rect.top, ...lines.map((r) => r.bottom)],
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

type Kind = 'column' | 'row';

// The whole column or row, so the menu or the drag shows what it acts on.
function select(kind: Kind, index: number) {
  if (!table.value) return;
  const { pos, node } = table.value;
  const map = TableMap.get(node);
  const cell = props.editor.state.doc.resolve(pos + 1 + map.map[kind === 'column' ? index : index * map.width]!);
  const selection = kind === 'column' ? CellSelection.colSelection(cell) : CellSelection.rowSelection(cell);
  props.editor.view.dispatch(props.editor.state.tr.setSelection(selection));
}

// A press that moves becomes a drag: the column or row lands on the border nearest the pointer, a line shows which.
// gap: the index of that border, 0 before the first.
const drag = shallowRef<{ kind: Kind; from: number; x: number; y: number; moved: boolean; gap: number } | null>(null);
// The click that follows the drop must not open the menu.
let dropped = false;
function press(kind: Kind, index: number, event: PointerEvent) {
  dropped = false;
  if (event.button !== 0) return;
  (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
  drag.value = { kind, from: index, x: event.clientX, y: event.clientY, moved: false, gap: index };
}
function pull(event: PointerEvent) {
  const pressed = drag.value;
  if (!pressed || !table.value) return;
  if (!pressed.moved && Math.hypot(event.clientX - pressed.x, event.clientY - pressed.y) < 6) return;
  if (!pressed.moved) select(pressed.kind, pressed.from);
  const edges = pressed.kind === 'column' ? table.value.columnEdges : table.value.rowEdges;
  const at = pressed.kind === 'column' ? event.clientX : event.clientY;
  let gap = 0;
  edges.forEach((edge, index) => Math.abs(edge - at) < Math.abs(edges[gap]! - at) && (gap = index));
  drag.value = { ...pressed, moved: true, gap };
}
function drop() {
  const pressed = drag.value;
  drag.value = null;
  if (!pressed?.moved) return;
  dropped = true;
  const to = pressed.gap > pressed.from ? pressed.gap - 1 : pressed.gap;
  if (to === pressed.from) return;
  const move = pressed.kind === 'column' ? moveTableColumn : moveTableRow;
  const pos = table.value!.pos;
  move({ from: pressed.from, to })(props.editor.state, (tr) => props.editor.view.dispatch(headerFirst(tr, pos)));
  props.editor.commands.focus();
}

// Markdown wants the header first: whichever row lands there becomes it, the one it was a plain row.
// In the same transaction, so one undo puts both back.
function headerFirst(tr: Transaction, pos: number) {
  const { tableHeader, tableCell } = tr.doc.type.schema.nodes;
  tr.doc.nodeAt(pos)?.forEach((row, rowOffset, index) =>
    row.forEach((cell, cellOffset) => {
      const type = index === 0 ? tableHeader! : tableCell!;
      if (cell.type !== type) tr.setNodeMarkup(pos + 1 + rowOffset + 1 + cellOffset, type, cell.attrs);
    }),
  );
  return tr;
}
const dropLine = computed(() => {
  const pressed = drag.value;
  if (!pressed?.moved || !table.value) return null;
  const { rect, columnEdges, rowEdges } = table.value;
  return pressed.kind === 'column'
    ? { left: `${columnEdges[pressed.gap]! - 1}px`, top: `${rect.top}px`, width: '2px', height: `${rect.height}px` }
    : { left: `${rect.left}px`, top: `${rowEdges[pressed.gap]! - 1}px`, width: `${rect.width}px`, height: '2px' };
});

// Selects the whole column or row, then opens its menu.
function open(kind: Kind, index: number, spot: Spot) {
  if (dropped) return void (dropped = false);
  select(kind, index);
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
        class="fixed z-10 -translate-1/2 touch-none"
        :style="{ left: `${spot.left}px`, top: `${spot.top}px` }"
        @mousedown.prevent
        @pointerdown="press('column', index, $event)"
        @pointermove="pull"
        @pointerup="drop"
        @pointercancel="drag = null"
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
        class="fixed z-10 -translate-1/2 touch-none"
        :style="{ left: `${spot.left}px`, top: `${spot.top}px` }"
        @mousedown.prevent
        @pointerdown="press('row', index, $event)"
        @pointermove="pull"
        @pointerup="drop"
        @pointercancel="drag = null"
        @click="open('row', index, spot)"
      />
    </template>
    <div v-if="dropLine" class="pointer-events-none fixed z-10 bg-primary" :style="dropLine" />
  </template>
  <UDropdownMenu
    v-model:open="menuOpen"
    :items="menu?.items"
    :content="{ align: 'start', onCloseAutoFocus: (event: Event) => event.preventDefault() }"
  >
    <span class="fixed size-0" :style="{ left: `${menu?.left}px`, top: `${(menu?.top ?? 0) + 12}px` }" />
  </UDropdownMenu>
</template>
