<script setup lang="ts">
import type { NotesGraph, User } from '~/types/items';

type Note = NotesGraph['notes'][number];

const { icons } = useIcons();

// mini: in a narrow panel, the card of the hovered cell in a popover drawn out of the panel, no legend.
const props = defineProps<{ graph: NotesGraph; selected?: string; mini?: boolean }>();

// The notes in a grid of squares: a square on screen keeps its size, the zoom changes how much of the map it covers.
// Each step of zoom splits a square in four. Its shade says how many notes the server placed in it, at this zoom.
const CELL = 12;
const STEP = CELL + 2;
const SHADES = [0.25, 0.5, 0.75, 1];
// 25 %: the whole map in a few squares. Below, nothing more to see.
const MIN_LEVEL = -2;
// Deep enough for the fullest square to hold two notes at most, no deeper: 400 % to 3200 %.
const MAX_LEVEL = 5;
const maxLevel = computed(() => {
  for (let step = 2; step < MAX_LEVEL; step++) {
    const span = {
      w: (STEP * 100) / (width.value * 2 ** step || 1),
      h: (STEP * 100) / (height.value * 2 ** step || 1),
    };
    if ([...binNotes(props.graph.notes, span.w, span.h).values()].every((list) => list.length <= 2)) return step;
  }
  return MAX_LEVEL;
});
const level = ref(0);
const offset = ref({ x: 0, y: 0 });

const view = useTemplateRef('view');
const { width, height } = useElementSize(view);
const scale = computed(() => 2 ** level.value);

// The server lays the notes out in % of the view; a note's place in px from the view's corner, and back.
const toScreen = (x: number, y: number) => ({
  x: ((50 + (x - 50) * scale.value) / 100) * width.value + offset.value.x,
  y: ((50 + (y - 50) * scale.value) / 100) * height.value + offset.value.y,
});
const toMap = (sx: number, sy: number) => ({
  x: (((sx - offset.value.x) / width.value) * 100 - 50) / scale.value + 50,
  y: (((sy - offset.value.y) / height.value) * 100 - 50) / scale.value + 50,
});
// A square's side in map units, on each axis.
const side = computed(() => ({
  w: (STEP * 100) / (width.value * scale.value || 1),
  h: (STEP * 100) / (height.value * scale.value || 1),
}));
const keyAt = (x: number, y: number) => `${Math.floor(x / side.value.w)},${Math.floor(y / side.value.h)}`;
const noteKey = (note: Note) => keyAt(note.x ?? 50, note.y ?? 50);
function cellAt(key: string) {
  const [col, row] = key.split(',').map(Number) as [number, number];
  return toScreen(col * side.value.w, row * side.value.h);
}

const cells = computed(() => binNotes(props.graph.notes, side.value.w, side.value.h));
const steps = computed(() => shadeSteps([...cells.value.values()].map((list) => list.length)));
const shade = (key: string) => SHADES[shadeOf(steps.value, cells.value.get(key)?.length ?? 1)]!;
// The notes each shade stands for at this zoom, for the legend: 1, 2–3, 4–9…; the lighter shades unused when few.
const legend = computed(() => {
  let low = 1;
  const ranges = steps.value.map((step) => {
    const range = { text: low === step ? `${step}` : `${low}–${step}`, high: step };
    low = step + 1;
    return range;
  });
  return SHADES.map((amount, i) => ({ amount, range: ranges[i - (SHADES.length - ranges.length)] }));
});

const byId = computed(() => new Map(props.graph.notes.map((note) => [note.id, note])));
const linksOf = computed(() => {
  const ends = new Map<string, string[]>();
  for (const { source, target } of props.graph.links) {
    ends.set(source, [...(ends.get(source) ?? []), target]);
    ends.set(target, [...(ends.get(target) ?? []), source]);
  }
  return ends;
});

// The hovered square's lines, an Ultra feature (none without it), as the account chose (Settings > Appearance): at all,
// then its [[links]], its #tags.
const me = useNuxtData<User>('me').data;
const { has } = usePro();
const lines = computed(() => has('graphLinks') && (me.value?.graph_links ?? true));
const noteLines = computed(() => lines.value && (me.value?.graph_note_links ?? true));
const tagLines = computed(() => lines.value && (me.value?.graph_tag_links ?? true));
// The biggest #tags as labels at rest, an Ultra feature the account may turn off: else only the active square's.
const allTags = computed(() => has('graphTags') && (me.value?.graph_tags ?? true));

// The square under the pointer, or a tag's label: it lights up the squares it reaches.
const hovered = ref<string | null>(null);
const hoveredTag = ref<string | null>(null);
const selectedKey = computed(() => {
  const note = props.selected ? byId.value.get(props.selected) : undefined;
  return note ? noteKey(note) : null;
});
const from = computed(() => (hoveredTag.value ? null : (hovered.value ?? selectedKey.value)));
// The squares reached, with how many links reach each: by the [[links]] of the active square, or holding the tag.
const lit = computed(() => {
  const reached = new Map<string, number>();
  if (hoveredTag.value) {
    for (const note of props.graph.notes) if (note.tags?.includes(hoveredTag.value)) reached.set(noteKey(note), 1);
    return reached;
  }
  if (!noteLines.value) return reached;
  for (const note of (from.value && cells.value.get(from.value)) || [])
    for (const id of linksOf.value.get(note.id) ?? []) {
      const other = byId.value.get(id);
      const key = other && noteKey(other);
      if (key && key !== from.value) reached.set(key, (reached.get(key) ?? 0) + 1);
    }
  return reached;
});
const active = computed(() => !!hoveredTag.value || (!!from.value && cells.value.has(from.value)));
// The #tags of the active square's notes, with how many of them carry each; their lines with tagLines.
const squareTags = computed(() => {
  const counts = new Map<string, number>();
  for (const note of (from.value && cells.value.get(from.value)) || [])
    for (const tag of note.tags ?? []) counts.set(tag, (counts.get(tag) ?? 0) + 1);
  return counts;
});
const fromTags = computed(() => (tagLines.value ? squareTags.value : new Map<string, number>()));
// A tag of the active square, or hovered, in the primary color; the others fade while a square is active.
function tagClass(tag: string) {
  if (hoveredTag.value === tag || (from.value && squareTags.value.has(tag))) return 'font-medium text-primary';
  return active.value ? 'text-dimmed opacity-50' : 'text-muted';
}

/** The center of a square, or a tag's place, in px from the view's corner. */
function endAt(end: string) {
  if (end.startsWith('#')) {
    const point = props.graph.tag_positions?.[end.slice(1)];
    return toScreen(point?.x ?? 50, point?.y ?? 50);
  }
  const { x, y } = cellAt(end);
  return { x: x + CELL / 2, y: y + CELL / 2 };
}

// The pointer rests on a square before it lights up: sweeping across the grid changes nothing.
let rest: ReturnType<typeof setTimeout> | undefined;
function hoverLater(key: string | null) {
  clearTimeout(rest);
  if (key !== hovered.value) rest = setTimeout(() => (hovered.value = key), key ? 90 : 60);
}
function leave() {
  clearTimeout(rest);
  hovered.value = null;
  hoveredTag.value = null;
}
onBeforeUnmount(() => clearTimeout(rest));

// The squares on screen; a margin keeps one cut by the edge.
const onScreen = computed(() =>
  [...cells.value.keys()].filter((key) => {
    const { x, y } = cellAt(key);
    return x > -STEP && y > -STEP && x < width.value && y < height.value;
  }),
);
// Few squares on screen: the ones holding a single note are links of the page (keyboard, screen readers, the e2e).
const LINK_LIMIT = 200;
const linked = computed(() =>
  onScreen.value.length > LINK_LIMIT
    ? []
    : onScreen.value.flatMap((key) => {
        const list = cells.value.get(key)!;
        return list.length === 1 ? [{ key, note: list[0]!, at: cellAt(key) }] : [];
      }),
);

// The biggest tags as labels, at the place the server gave them, one per region of the screen. Without allTags, only
// the active square's tags, all of them, and the hovered label's, so the pointer can reach it.
const TAG_CELL = { width: 96, height: 24 };
const tagLabels = computed(() => {
  const counts = new Map<string, number>();
  if (allTags.value)
    for (const note of props.graph.notes)
      for (const tag of note.tags ?? []) counts.set(tag, (counts.get(tag) ?? 0) + 1);
  else for (const [tag, count] of squareTags.value) counts.set(tag, count);
  if (hoveredTag.value && !counts.has(hoveredTag.value)) counts.set(hoveredTag.value, 1);
  const shown: { tag: string; x: number; y: number }[] = [];
  for (const [tag] of [...counts].sort((a, b) => b[1] - a[1])) {
    const point = props.graph.tag_positions?.[tag];
    if (!point) continue;
    const { x, y } = toScreen(point.x ?? 50, point.y ?? 50);
    if (x < 16 || y < 8 || x > width.value - 16 || y > height.value - 8) continue;
    if (allTags.value && shown.some((o) => Math.abs(o.x - x) < TAG_CELL.width && Math.abs(o.y - y) < TAG_CELL.height))
      continue;
    shown.push({ tag, x, y });
    if (shown.length >= (props.mini ? 6 : 18)) break;
  }
  return shown;
});

// The card of the hovered square.
const [DefineCard, ReuseCard] = createReusableTemplate();
const cardNotes = computed(() => (hovered.value && cells.value.get(hovered.value)) || null);
const cardLinks = computed(() => [
  ...new Set((cardNotes.value ?? []).flatMap((note) => linksOf.value.get(note.id) ?? [])),
]);
const cardTags = computed(() => {
  const counts = new Map<string, number>();
  for (const note of cardNotes.value ?? [])
    for (const tag of note.tags ?? []) counts.set(tag, (counts.get(tag) ?? 0) + 1);
  return [...counts]
    .sort((a, b) => b[1] - a[1])
    .slice(0, 4)
    .map(([tag]) => `#${tag}`)
    .join(' ');
});
const CARD_TITLES = 5;
// mini: the popover hangs on the hovered square, out of the panel.
const anchor = computed(() => {
  if (!hovered.value || !view.value) return undefined;
  const { x, y } = cellAt(hovered.value);
  const rect = view.value.getBoundingClientRect();
  const box = new DOMRect(rect.left + x, rect.top + y, CELL, CELL);
  return { getBoundingClientRect: () => box };
});

/** Zooms to a level, keeping the point under (x, y) — in px from the view's corner, its center by default — in place. */
function zoomTo(next: number, x = width.value / 2, y = height.value / 2) {
  next = Math.min(Math.max(next, MIN_LEVEL), maxLevel.value);
  if (next === level.value) return;
  const point = toMap(x, y);
  level.value = next;
  const now = toScreen(point.x, point.y);
  offset.value = { x: offset.value.x + x - now.x, y: offset.value.y + y - now.y };
  leave();
}

// Every step of zoom, picked from the menu of the percentage.
const zoomLevels = computed(() =>
  Array.from({ length: maxLevel.value - MIN_LEVEL + 1 }, (_, i) => MIN_LEVEL + i).map((step) => ({
    label: `${2 ** step * 100} %`,
    type: 'checkbox' as const,
    checked: step === level.value,
    onSelect: () => zoomTo(step),
  })),
);

function recenter() {
  level.value = 0;
  offset.value = { x: 0, y: 0 };
}

// The wheel, and a trackpad pinch (a wheel with ctrlKey for the browser), a step of zoom per notch: squares split or
// merge, no in-between. passive: false keeps the page from scrolling. mini: only ⌘/Ctrl + wheel or a pinch zooms.
let wheel = 0;
useEventListener(
  view,
  'wheel',
  (event: WheelEvent) => {
    if (props.mini && !event.ctrlKey && !event.metaKey) return;
    event.preventDefault();
    wheel += event.deltaY * (event.ctrlKey ? 1 : 0.25);
    if (Math.abs(wheel) < 40) return;
    const rect = view.value!.getBoundingClientRect();
    zoomTo(level.value - Math.sign(wheel), event.clientX - rect.left, event.clientY - rect.top);
    wheel = 0;
  },
  { passive: false },
);

// Drag the background to move around the graph; pinch with two fingers to zoom (a touch screen sends no wheel).
let drag: { x: number; y: number; from: { x: number; y: number } } | null = null;
let moved = false;
const fingers = new Map<number, { x: number; y: number }>();
let pinch: number | null = null; // the distance between the fingers at the last step of zoom
const spread = () => {
  const [a, b] = [...fingers.values()] as [{ x: number; y: number }, { x: number; y: number }];
  return Math.hypot(a.x - b.x, a.y - b.y);
};
// A pinch opening or closing by half again takes a step of zoom.
const PINCH_STEP = 1.5;

function startDrag(event: PointerEvent) {
  if (event.button !== 0) return;
  fingers.set(event.pointerId, { x: event.clientX, y: event.clientY });
  if (fingers.size === 2) {
    drag = null;
    pinch = spread();
    moved = true; // the fingers lifting must not open a square
    return;
  }
  drag = { x: event.clientX, y: event.clientY, from: offset.value };
  moved = false;
}

useEventListener(window, 'pointermove', (event: PointerEvent) => {
  if (fingers.has(event.pointerId)) fingers.set(event.pointerId, { x: event.clientX, y: event.clientY });
  if (pinch !== null && fingers.size === 2) {
    const distance = spread();
    const ratio = distance / pinch;
    if (ratio > PINCH_STEP || ratio < 1 / PINCH_STEP) {
      const rect = view.value!.getBoundingClientRect();
      const [a, b] = [...fingers.values()] as [{ x: number; y: number }, { x: number; y: number }];
      zoomTo(level.value + (ratio > 1 ? 1 : -1), (a.x + b.x) / 2 - rect.left, (a.y + b.y) / 2 - rect.top);
      pinch = distance;
    }
    return;
  }
  if (!drag) return;
  const dx = event.clientX - drag.x;
  const dy = event.clientY - drag.y;
  if (Math.hypot(dx, dy) > 3) moved = true;
  offset.value = { x: drag.from.x + dx, y: drag.from.y + dy };
  if (moved) leave();
});
function lift(event: PointerEvent) {
  fingers.delete(event.pointerId);
  if (fingers.size < 2) pinch = null;
  drag = null;
}
useEventListener(window, 'pointerup', lift);
useEventListener(window, 'pointercancel', lift);

// A finger covers more than a mouse: it reaches farther around a square.
const coarse = useMediaQuery('(pointer: coarse)');

/** The square holding notes nearest the pointer, within reach, if any. */
function keyUnder(event: MouseEvent) {
  const rect = view.value!.getBoundingClientRect();
  const corner = cellAt('0,0');
  return cellNear(
    event.clientX - rect.left - corner.x,
    event.clientY - rect.top - corner.y,
    { step: STEP, cell: CELL, reach: coarse.value ? 16 : 10, stick: 4 },
    (key) => cells.value.has(key),
    hovered.value,
  );
}

function pointerMove(event: PointerEvent) {
  if (drag || (event.target as HTMLElement).closest('[data-tag], [data-tools]')) return;
  hoverLater(keyUnder(event));
}

// A drag that ends on a square must not open it.
function swallowClickAfterDrag(event: MouseEvent) {
  if (!moved) return;
  event.preventDefault();
  event.stopPropagation();
  moved = false;
}

// A square of one note opens it, a square of several zooms into it. The links of the page open by themselves.
function openCell(event: MouseEvent) {
  if ((event.target as HTMLElement).closest('a, button')) return;
  const key = keyUnder(event);
  const list = key && cells.value.get(key);
  if (!key || !list) return;
  if (list.length === 1) return navigateTo(`/notes/${list[0]!.id}`);
  const { x, y } = cellAt(key);
  zoomTo(level.value + 1, x + CELL / 2, y + CELL / 2);
}

// The canvas draws the squares: the ones not reached first, sunk into the background while a square is active, then
// the links of the active square over them, then the squares it reaches over the links.
const canvas = useTemplateRef('canvas');
const probe = useTemplateRef('probe');
// A theme or mode switch changes the tokens the canvas reads.
const theme = ref(0);
useMutationObserver(document.documentElement, () => theme.value++, { attributes: true });

let frame = 0;
watchEffect(() => {
  void [cells.value, onScreen.value, lit.value, from.value, active.value, fromTags.value, theme.value];
  cancelAnimationFrame(frame);
  frame = requestAnimationFrame(draw);
});
onBeforeUnmount(() => cancelAnimationFrame(frame));

function draw() {
  const el = canvas.value;
  if (!el || !probe.value) return;
  const ratio = window.devicePixelRatio;
  el.width = width.value * ratio;
  el.height = height.value * ratio;
  const ctx = el.getContext('2d')!;
  ctx.setTransform(ratio, 0, 0, ratio, 0, 0);

  // Solid colors, the primary mixed into the background: the links drawn under a square do not show through it.
  const background = props.mini ? 'var(--ui-bg-muted)' : 'var(--ui-bg)';
  const colors = new Map<number, string>();
  const color = (amount: number) => {
    if (!colors.has(amount)) {
      probe.value!.style.color = `color-mix(in srgb, var(--ui-primary) ${amount * 100}%, ${background})`;
      colors.set(amount, getComputedStyle(probe.value!).color);
    }
    return colors.get(amount)!;
  };
  const reached = (key: string) => key === from.value || lit.value.has(key);
  const paint = (keys: string[]) => {
    const groups = Map.groupBy(keys, (key) =>
      color(key === from.value ? 1 : shade(key) * (active.value && !lit.value.has(key) ? 0.3 : 1)),
    );
    for (const [fill, group] of groups) {
      ctx.fillStyle = fill;
      ctx.beginPath();
      for (const key of group) {
        const { x, y } = cellAt(key);
        ctx.roundRect(x, y, CELL, CELL, 3);
      }
      ctx.fill();
    }
  };

  paint(onScreen.value.filter((key) => !active.value || !reached(key)));
  if (!active.value) return;
  if (from.value) {
    const start = endAt(from.value);
    const ends = [...lit.value, ...[...fromTags.value].map(([tag, count]) => [tagNode(tag), count] as const)];
    ctx.strokeStyle = ctx.fillStyle = color(1);
    ctx.globalAlpha = 0.7;
    for (const [key, count] of ends) {
      const end = endAt(key);
      // Thicker for more links; a tag's count (notes of the square carrying it) climbs faster, so its scale is gentler.
      ctx.lineWidth = key.startsWith('#') ? Math.min(1 + Math.log2(count) / 2, 2.5) : Math.min(1 + Math.log2(count), 4);
      ctx.beginPath();
      ctx.moveTo(start.x, start.y);
      ctx.lineTo(end.x, end.y);
      ctx.stroke();
      // A tag without its label on screen: a dot where it is.
      if (key.startsWith('#')) {
        ctx.beginPath();
        ctx.arc(end.x, end.y, 2.5, 0, 2 * Math.PI);
        ctx.fill();
      }
    }
    ctx.globalAlpha = 1;
  }
  // Reached squares off screen still draw: their link comes into view.
  paint([...lit.value.keys(), ...(from.value ? [from.value] : [])].filter((key) => cells.value.has(key)));
}
</script>

<template>
  <div
    ref="view"
    class="relative size-full cursor-grab touch-none overflow-hidden select-none active:cursor-grabbing"
    :class="{ 'rounded-md bg-muted': mini }"
    data-settled
    @pointerdown="startDrag"
    @pointermove="pointerMove"
    @pointerleave="leave"
    @click.capture="swallowClickAfterDrag"
    @click="openCell"
  >
    <canvas ref="canvas" class="pointer-events-none absolute inset-0 size-full" aria-hidden="true" />
    <span ref="probe" class="hidden" />

    <!-- Over their square, transparent: the canvas draws it. -->
    <NuxtLink
      v-for="{ key, note, at } in linked"
      :key="note.id"
      :to="`/notes/${note.id}`"
      draggable="false"
      :aria-label="displayTitle(note.title, $t('untitled'))"
      :style="{ left: `${at.x}px`, top: `${at.y}px`, width: `${CELL}px`, height: `${CELL}px` }"
      class="absolute rounded-[3px] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
      @focus="hovered = key"
      @blur="hovered = null"
    />

    <NuxtLink
      v-for="{ tag, x, y } in tagLabels"
      :key="tag"
      :to="tagPath(tag)"
      draggable="false"
      data-tag
      :style="{ left: `${x}px`, top: `${y}px` }"
      class="absolute max-w-32 -translate-x-1/2 -translate-y-1/2 truncate rounded-sm px-0.5 text-xs transition-colors duration-150"
      :class="[mini ? 'bg-muted' : 'bg-default', tagClass(tag)]"
      @mouseenter="hoveredTag = tag"
      @mouseleave="hoveredTag = null"
      @focus="hoveredTag = tag"
      @blur="hoveredTag = null"
      >#{{ tag }}</NuxtLink
    >

    <DefineCard v-if="cardNotes">
      <template v-if="cardNotes.length === 1">
        <span class="shrink-0 truncate font-medium">{{ displayTitle(cardNotes[0]!.title, $t('untitled')) }}</span>
        <span class="shrink-0 truncate text-muted">{{ cardNotes[0]!.path }}</span>
      </template>
      <span v-else class="shrink-0 truncate font-medium">{{ $t('graph.notes', cardNotes.length) }}</span>
      <span v-if="cardTags" class="shrink-0 truncate text-primary">{{ cardTags }}</span>
      <ul class="mt-1 flex min-h-0 flex-col gap-0.5 overflow-hidden border-t border-default pt-1">
        <template v-if="cardNotes.length === 1">
          <li v-for="id in cardLinks.slice(0, CARD_TITLES)" :key="id" class="flex gap-2">
            <span class="truncate">{{ displayTitle(byId.get(id)?.title, $t('untitled')) }}</span>
            <span class="ml-auto shrink-0 text-primary">{{ $t('graph.link') }}</span>
          </li>
          <li v-if="!cardLinks.length" class="text-muted">{{ $t('graph.noLink') }}</li>
        </template>
        <template v-else>
          <li v-for="note in cardNotes.slice(0, CARD_TITLES)" :key="note.id" class="truncate">
            {{ displayTitle(note.title, $t('untitled')) }}
          </li>
          <li v-if="cardNotes.length > CARD_TITLES" class="text-muted">
            {{ $t('graph.more', cardNotes.length - CARD_TITLES) }}
          </li>
        </template>
      </ul>
      <span v-if="cardNotes.length > 1" class="shrink-0 text-muted">{{ $t('graph.links', cardLinks.length) }}</span>
    </DefineCard>
    <!-- Pinned to the view's corner: it does not jump after the pointer. -->
    <div
      v-if="cardNotes && !mini"
      class="pointer-events-none absolute top-3 left-3 z-20 flex w-64 flex-col gap-1 rounded-md bg-default p-2 text-xs shadow-lg ring ring-default"
    >
      <ReuseCard />
    </div>
    <UPopover
      v-if="mini"
      mode="hover"
      :open="!!cardNotes"
      :reference="anchor"
      :content="{ side: 'left' }"
      :ui="{ content: 'pointer-events-none flex max-h-48 w-64 flex-col gap-1 p-2 text-xs' }"
    >
      <template #content><ReuseCard /></template>
    </UPopover>

    <!-- The shades, as GitHub's contributions: a fixed width while the zoom changes what each stands for, in its tooltip. -->
    <div
      v-if="!mini"
      class="absolute bottom-3 left-3 z-30 flex items-center gap-1 rounded-md bg-default/80 px-2 py-1.5 text-xs text-muted backdrop-blur"
      data-tools
      @pointerdown.stop
      @click.stop
    >
      {{ $t('graph.fewer') }}
      <UTooltip
        v-for="{ amount, range } in legend"
        :key="amount"
        :text="range ? $t('graph.perCell', { range: range.text }, range.high) : $t('graph.unusedShade')"
      >
        <span
          class="size-2.5 rounded-[3px]"
          :style="{ background: `color-mix(in srgb, var(--ui-primary) ${amount * 100}%, var(--ui-bg))` }"
        />
      </UTooltip>
      {{ $t('graph.denser') }}
    </div>

    <!-- @pointerdown.stop: a click on a button is not the start of a drag; @click.stop: a tap between two buttons does
         not open the square under the bar. Bigger buttons for a finger. -->
    <div
      class="absolute right-3 bottom-3 z-30 flex gap-0.5 rounded-md bg-default/80 p-0.5 backdrop-blur pointer-coarse:gap-1 pointer-coarse:p-1 pointer-coarse:[&_button]:p-2.5"
      data-tools
      @pointerdown.stop
      @click.stop
    >
      <UTooltip :text="$t('graph.zoomOut')">
        <UButton
          :icon="icons.zoomOut"
          color="neutral"
          variant="ghost"
          size="sm"
          :aria-label="$t('graph.zoomOut')"
          :disabled="level <= MIN_LEVEL"
          @click="zoomTo(level - 1)"
        />
      </UTooltip>
      <!-- Between − and +, wide enough for 3200 %: the bar keeps its width from one step to the next. -->
      <UDropdownMenu :items="zoomLevels" :content="{ side: 'top', align: 'center' }">
        <UButton
          :label="`${scale * 100} %`"
          :aria-label="$t('graph.zoomLevel')"
          color="neutral"
          variant="ghost"
          size="sm"
          class="w-14 justify-center text-xs text-muted tabular-nums"
        />
      </UDropdownMenu>
      <UTooltip :text="$t('graph.zoomIn')">
        <UButton
          :icon="icons.zoomIn"
          color="neutral"
          variant="ghost"
          size="sm"
          :aria-label="$t('graph.zoomIn')"
          :disabled="level >= maxLevel"
          @click="zoomTo(level + 1)"
        />
      </UTooltip>
      <UTooltip :text="$t('graph.recenter')">
        <UButton
          :icon="icons.recenter"
          color="neutral"
          variant="ghost"
          size="sm"
          :aria-label="$t('graph.recenter')"
          @click="recenter"
        />
      </UTooltip>
      <UTooltip v-if="mini && selected" :text="$t('related.showGraph')">
        <UButton
          :icon="icons.expand"
          :to="{ path: '/graph', query: { note: selected } }"
          :aria-label="$t('related.showGraph')"
          color="neutral"
          variant="ghost"
          size="sm"
        />
      </UTooltip>
    </div>
  </div>
</template>
