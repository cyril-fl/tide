<script setup lang="ts">
import type { Pinned, Recent, TagCount, User } from '~/types/items';

// The lists come from AppSidebar, which outlives this component (gone with the rail or the settings' nav) and keeps them loaded.
const props = defineProps<{ pinned: Pinned[]; recent: Recent[]; tagCounts: TagCount[] }>();

// The sections of the notes' sidebar, in the account's order: open, favorites, pinned, recent, folders, saved searches, tags.
const { icons } = useIcons();
const { locale, t } = useI18n();

const route = useRoute();
const { createFolder, pinItem } = useItems();
const { tagMenu, itemMenu } = useItemMenus();
const { addSavedSearch } = useSavedSearches();
const { besideClick } = useSplit();
const { has } = usePlan();
const { data: me } = useNuxtData<User>('me');

const { sections } = useSidebarSections();
const bottom = computed(() => sections.value.findLast((s) => s.shown)?.id);
const favorites = computed(() => props.pinned.filter((item) => item.kind === 'folder'));
const pinnedNotes = computed(() => props.pinned.filter((item) => item.kind === 'note'));
// A pinned note is already one click away: Recent lists the others, so the open note lights up once.
const recentNotes = computed(() =>
  props.recent.filter((note) => !pinnedNotes.value.some((pinned) => pinned.id === note.id)).slice(0, 5),
);
// The API gives the most used first (the editor's suggestions want that), the sidebar reads them by name.
const tags = computed(() => props.tagCounts.toSorted((a, b) => a.value.localeCompare(b.value, locale.value)));
// Ultra: the tabs of the editor's panels, back to one without changing the others; a note being created has no page yet.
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
// On a tag page, a click on a tag includes it, excludes it, then leaves it (utils/tagFilter.ts).
const tagFilter = computed(() => readTagFilter(route));

// Inside the v-for of the sections, where a ref by name would be an array.
const rootLink = shallowRef<unknown>();
const isOverRoot = useDropFolder(rootLink, () => null);
</script>

<template>
  <!-- The last section of the order sits against the bottom of the sidebar, even empty: an empty one pushes no other down. -->
  <div class="flex min-h-0 flex-1 flex-col gap-5 overflow-y-auto">
    <template v-for="s in sections" :key="s.id">
      <section v-if="s.id === 'favorites' && s.shown && favorites.length" :class="{ 'mt-auto': s.id === bottom }">
        <h2 class="px-2 pb-1 text-xs font-medium text-muted">{{ $t('sidebar.favorites') }}</h2>
        <UContextMenu v-for="folder in favorites" :key="folder.id" :items="itemMenu(folder)">
          <div class="row" :class="{ 'row-active': route.params.id === folder.id }">
            <UTooltip :text="$t('sidebar.removeFavorite')">
              <UButton
                :icon="icons.favorite"
                variant="link"
                size="sm"
                class="shrink-0 p-0"
                :aria-label="$t('sidebar.removeFavorite')"
                @click="pinItem(folder, false)"
              />
            </UTooltip>
            <NuxtLink :to="`/folders/${folder.id}`" class="flex-1 self-stretch truncate leading-7">{{
              folder.title
            }}</NuxtLink>
          </div>
        </UContextMenu>
      </section>

      <section v-if="s.id === 'pinned' && s.shown && pinnedNotes.length" :class="{ 'mt-auto': s.id === bottom }">
        <h2 class="px-2 pb-1 text-xs font-medium text-muted">{{ $t('sidebar.pinned') }}</h2>
        <UContextMenu v-for="note in pinnedNotes" :key="note.id" :items="itemMenu(note)">
          <div class="row" :class="{ 'row-active': route.params.id === note.id }">
            <UTooltip :text="$t('sidebar.unpin')">
              <UButton
                :icon="icons.pin"
                variant="link"
                size="sm"
                class="shrink-0 p-0"
                :aria-label="$t('sidebar.unpin')"
                @click="pinItem(note, false)"
              />
            </UTooltip>
            <NuxtLink
              :to="`/notes/${note.id}`"
              class="flex min-w-0 flex-1 items-center gap-2 self-stretch leading-7"
              @click="besideClick(note.id)($event)"
            >
              <span class="truncate">{{ displayTitle(note.title, $t('untitled')) }}</span>
              <!-- At the end of the row, in line with the chevrons of the folders. -->
              <span v-if="note.readonly" class="ml-auto flex size-5 shrink-0 items-center justify-center">
                <UIcon :name="icons.lock" :aria-label="$t('note.readonly')" class="size-3.5 text-muted" />
              </span>
            </NuxtLink>
          </div>
        </UContextMenu>
      </section>

      <section v-if="s.id === 'open' && s.shown && openPanels.length" :class="{ 'mt-auto': s.id === bottom }">
        <h2 class="px-2 pb-1 text-xs font-medium text-muted">{{ $t('sidebar.open') }}</h2>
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
      </section>

      <section v-if="s.id === 'recent' && s.shown && recentNotes.length" :class="{ 'mt-auto': s.id === bottom }">
        <h2 class="px-2 pb-1 text-xs font-medium text-muted">{{ $t('sidebar.recent') }}</h2>
        <UContextMenu v-for="note in recentNotes" :key="note.id" :items="itemMenu({ ...note, kind: 'note' })">
          <NuxtLink
            :to="`/notes/${note.id}`"
            class="row"
            :class="{ 'row-active': route.params.id === note.id }"
            @click="besideClick(note.id)($event)"
          >
            <UIcon :name="icons.recent" class="size-4 shrink-0 text-muted" />
            <span class="truncate">{{ displayTitle(note.title, $t('untitled')) }}</span>
            <!-- At the end of the row, in line with the chevrons of the folders. -->
            <span v-if="note.readonly" class="ml-auto flex size-5 shrink-0 items-center justify-center">
              <UIcon :name="icons.lock" :aria-label="$t('note.readonly')" class="size-3.5 text-muted" />
            </span>
          </NuxtLink>
        </UContextMenu>
      </section>

      <section v-if="s.id === 'folders' && s.shown" :class="{ 'mt-auto': s.id === bottom }">
        <div class="flex items-center">
          <NuxtLink
            :ref="(el) => (rootLink = el)"
            to="/"
            class="row flex-1 font-medium"
            :class="{ 'row-active': route.path === '/', 'row-over': isOverRoot }"
          >
            <UIcon :name="icons.notes" class="size-4 shrink-0" />
            {{ $t('common.notes') }}
          </NuxtLink>
          <UTooltip :text="$t('common.newFolder')">
            <UButton
              :icon="icons.add"
              color="neutral"
              variant="ghost"
              size="xs"
              :aria-label="$t('common.newFolder')"
              @click="createFolder()"
            />
          </UTooltip>
        </div>
        <FolderTree />
      </section>

      <section
        v-if="s.id === 'savedSearches' && s.shown && has('savedSearches')"
        :class="{ 'mt-auto': s.id === bottom }"
      >
        <div class="flex items-center justify-between ps-2">
          <h2 class="text-xs font-medium text-muted">{{ $t('sidebar.savedSearches') }}</h2>
          <UTooltip :text="$t('search.saved.addInside')">
            <UButton
              :icon="icons.add"
              color="neutral"
              variant="ghost"
              size="xs"
              :aria-label="$t('search.saved.addInside')"
              @click="addSavedSearch()"
            />
          </UTooltip>
        </div>
        <ul>
          <li v-for="search in (me?.saved_searches ?? []).filter((s) => !s.parent_id)" :key="search.id">
            <SavedSearchRow :search="search" :all="me?.saved_searches ?? []" />
          </li>
        </ul>
      </section>

      <section v-if="s.id === 'tags' && s.shown && tags.length" :class="{ 'mt-auto': s.id === bottom }">
        <!-- Laid out like the smart folders' header; always there, so selecting a tag moves nothing. -->
        <div class="flex items-center justify-between ps-2">
          <h2 class="text-xs font-medium text-muted">{{ $t('common.tags') }}</h2>
          <UTooltip :text="$t('sidebar.resetTags')">
            <UButton
              :icon="icons.reset"
              color="neutral"
              variant="ghost"
              size="xs"
              :disabled="!tagFilter.and.length && !tagFilter.not.length"
              :aria-label="$t('sidebar.resetTags')"
              @click="navigateTo('/')"
            />
          </UTooltip>
        </div>
        <div class="flex flex-wrap gap-1.5 px-2">
          <UContextMenu v-for="tag in tags" :key="tag.value" :items="tagMenu(tag.value)">
            <UButton
              :to="tagFilterPath(nextTagFilter(tagFilter, tag.value))"
              :label="`#${tag.value}`"
              size="xs"
              :color="tagFilter.not.includes(tag.value) ? 'error' : 'primary'"
              :variant="tagFilter.and.includes(tag.value) ? 'solid' : 'soft'"
              :aria-pressed="tagFilter.and.includes(tag.value) || tagFilter.not.includes(tag.value)"
              class="max-w-full font-normal"
              :class="{ 'line-through': tagFilter.not.includes(tag.value) }"
              :ui="{ label: 'truncate' }"
            />
          </UContextMenu>
        </div>
      </section>
    </template>
  </div>
</template>
