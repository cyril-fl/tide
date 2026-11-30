<script setup lang="ts">
// Same page for every note: the panels keep their editors from one note to the next.
definePageMeta({ key: 'note' });

const route = useRoute();
const { t } = useI18n();
const tabs = useTabs();
const split = useSplit();
// On a phone the panels stack.
const phone = usePhone();
const wide = computed(() => !phone.value);
const splitter = useTemplateRef<ComponentPublicInstance>('splitter');
const min = useStackedMin(splitter);

// The address opens its note in the panel showing it, else in the current one; a note not saved refuses (useTabs).
tabs.route(route.params.id as string);
onBeforeRouteUpdate((to) => tabs.route(to.params.id as string));
onUnmounted(useRouter().afterEach((to, _from, failure) => tabs.settle(to.path, !!failure)));
// A narrower screen folds the panels that no longer fit into the last one kept.
watch(split.fits, (max) => tabs.fit(max), { immediate: true });

useHead({
  title: () =>
    displayTitle(tabs.current.value.tabs.find((tab) => tab.id === tabs.current.value.active)?.title, t('untitled')),
});

// The panels' sizes, kept for each number of panels: a new panel takes an even share.
const sizes = useLocalStorage<Record<number, number[]>>('note-panel-sizes', {});
// Reka orders its panels by an `order` it reads once, when each mounts: a panel opened at the top or left takes one between
// its neighbours', the others keep theirs, or the handle would work the wrong way round.
const orders = new Map<string, number>();
function order(ids: string[]) {
  ids.forEach((id, i) => {
    if (orders.has(id)) return;
    const before = orders.get(ids[i - 1] ?? '');
    const after = ids
      .slice(i + 1)
      .map((other) => orders.get(other))
      .find((value) => value !== undefined);
    orders.set(id, before === undefined ? (after ?? 1) - 1 : after === undefined ? before + 1 : (before + after) / 2);
  });
}
const items = computed(() => {
  order(split.panels.value.map((panel) => panel.id));
  return split.panels.value.map((panel, index, all) => ({
    id: panel.id,
    slot: 'panel' as const,
    order: orders.get(panel.id),
    defaultSize: sizes.value[all.length]?.[index] ?? 100 / all.length,
    minSize: wide.value ? 15 : min(200, 15),
  }));
});
const keep = (layout: number[]) => layout.length > 1 && (sizes.value = { ...sizes.value, [layout.length]: layout });

// The panel keeps the related notes and the graph from one note to the next, not for a note opened long after.
onUnmounted(() => clearNuxtState(['related-shown', 'graph-shown']));
</script>

<template>
  <USplitter
    ref="splitter"
    :items="items"
    :orientation="wide ? 'horizontal' : 'vertical'"
    class="min-h-0 flex-1"
    :ui="{ handle: wide ? undefined : 'border-y border-default' }"
    @layout="keep"
  >
    <template #panel="{ item, index }">
      <NotePanel :panel="item.id" :index="index" :stacked="!wide" />
    </template>
  </USplitter>
</template>
