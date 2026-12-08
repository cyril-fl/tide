<script setup lang="ts">
// Ultra: the tabs of the editor's panels, back to one without changing the others; a note being created has no page yet.
const { icons } = useIcons();
const { t } = useI18n();
const route = useRoute();
const { has } = usePlan();
const tabs = useTabs();
const stacked = usePhone();
const placeIcons = {
  left: icons.openLeft,
  middle: icons.panelMiddle,
  right: icons.openRight,
  top: icons.openTop,
  bottom: icons.openBottom,
};
// Each named by its place among all the panels, before the ones holding only a note being created leave the list.
const openPanels = computed(() => {
  if (!has('splitView')) return [];
  const all = tabs.layout.value.panels;
  return all
    .map((panel, index) => {
      const place = panelPlace(index, all.length, stacked.value);
      return {
        ...panel,
        tabs: panel.tabs.filter((tab) => tab.id !== 'new'),
        label: place ? t(`sidebar.panelPlace.${place}`) : t('sidebar.panel', { n: index + 1 }),
        icon: place ? placeIcons[place] : icons.beside,
      };
    })
    .filter((panel) => panel.tabs.length);
});
// A single note is already in Recent.
const several = computed(() => openPanels.value.flatMap((panel) => panel.tabs).length > 1);
// Folded like the folders of the tree: until the next reload.
const foldedPanels = useState<string[]>('folded-panels', () => []);
const toggleFolded = (id: string) =>
  (foldedPanels.value = foldedPanels.value.includes(id)
    ? foldedPanels.value.filter((other) => other !== id)
    : [...foldedPanels.value, id]);
// The tab bar's own actions.
const tabMenu = (panelId: string, tab: { id: string; title?: string }, count: number) => [
  {
    label: t('sidebar.closeTab'),
    icon: icons.close,
    onSelect: () => tabs.closeTab(tab.id),
  },
  ...(count > 1
    ? [{ label: t('note.closeOthers'), icon: icons.closeOthers, onSelect: () => tabs.closeOthers(panelId, tab.id) }]
    : []),
];
// Shown in its panel first: from the note page the address follows, elsewhere it goes there.
async function openTab(panelId: string, id: string) {
  if (await tabs.select(panelId, id)) await navigateTo(`/notes/${id}`);
}
</script>

<template>
  <SidebarBlock v-if="several" :title="$t('sidebar.open')">
    <template v-for="panel in openPanels" :key="panel.id">
      <!-- Alone, the panel needs no name. -->
      <UContextMenu
        v-if="openPanels.length > 1"
        :items="[{ label: $t('note.closeAll'), icon: icons.close, onSelect: () => tabs.closeAll(panel.id) }]"
      >
        <button
          type="button"
          class="row w-full text-xs font-medium"
          :class="panel.id === tabs.layout.value.current ? 'text-primary' : 'text-muted'"
          :aria-expanded="!foldedPanels.includes(panel.id)"
          @click="toggleFolded(panel.id)"
        >
          <UIcon :name="panel.icon" class="size-4 shrink-0" />
          {{ panel.label }}
          <UIcon
            :name="icons.chevronRight"
            class="ms-auto size-3.5 shrink-0 transition-transform duration-150"
            :class="{ 'rotate-90': !foldedPanels.includes(panel.id) }"
          />
        </button>
      </UContextMenu>
      <div
        v-if="openPanels.length < 2 || !foldedPanels.includes(panel.id)"
        role="group"
        :aria-label="panel.label"
        :class="{ 'ms-4 border-s border-default ps-1': openPanels.length > 1 }"
      >
        <UContextMenu v-for="tab in panel.tabs" :key="tab.id" :items="tabMenu(panel.id, tab, panel.tabs.length)">
          <NuxtLink
            :to="`/notes/${tab.id}`"
            class="row"
            :class="{ 'row-active': route.params.id === tab.id }"
            @click.prevent="openTab(panel.id, tab.id)"
            @auxclick.middle.prevent="tabs.closeTab(tab.id)"
          >
            <UIcon :name="icons.note" class="size-4 shrink-0 text-muted" />
            <span class="truncate">{{ displayTitle(tab.title, $t('untitled')) }}</span>
          </NuxtLink>
        </UContextMenu>
      </div>
    </template>
  </SidebarBlock>
</template>
