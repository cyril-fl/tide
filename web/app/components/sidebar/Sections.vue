<script setup lang="ts">
import type { Component } from 'vue';
import { SidebarFolders, SidebarItems, SidebarOpenNotes, SidebarSavedSearches, SidebarTags } from '#components';
import type { Pinned, Recent, TagCount } from '~/types/items';

// The lists come from AppSidebar, which outlives this component (gone with the rail or the settings' nav) and keeps them loaded.
const props = defineProps<{ pinned: Pinned[]; recent: Recent[]; tagCounts: TagCount[] }>();

const { icons } = useIcons();
const { t } = useI18n();
const { sections } = useSidebarSections();
const shown = computed(() => sections.value.filter((s) => s.shown).map((s) => s.id));

const pinnedNotes = computed(() => props.pinned.filter((item) => item.kind === 'note'));
// A pinned note is already one click away: Recent lists the others, so the open note lights up once.
const recentNotes = computed(() =>
  props.recent
    .filter((note) => !pinnedNotes.value.some((pinned) => pinned.id === note.id))
    .slice(0, 5)
    .map((note) => ({ ...note, kind: 'note' as const })),
);

// What draws each section, and what it is given: a section hides itself when it has nothing to show.
const blocks = computed<Record<SidebarSectionId, { is: Component; props?: object }>>(() => ({
  open: { is: SidebarOpenNotes },
  favorites: {
    is: SidebarItems,
    props: {
      title: t('sidebar.favorites'),
      items: props.pinned.filter((item) => item.kind === 'folder'),
      icon: icons.favorite,
      unpinLabel: t('sidebar.removeFavorite'),
    },
  },
  pinned: {
    is: SidebarItems,
    props: { title: t('sidebar.pinned'), items: pinnedNotes.value, icon: icons.pin, unpinLabel: t('sidebar.unpin') },
  },
  recent: { is: SidebarItems, props: { title: t('sidebar.recent'), items: recentNotes.value, icon: icons.recent } },
  folders: { is: SidebarFolders },
  savedSearches: { is: SidebarSavedSearches },
  tags: { is: SidebarTags, props: { tagCounts: props.tagCounts } },
}));
</script>

<template>
  <!-- The last section of the order sits against the bottom of the sidebar, even empty: an empty one pushes no other down. -->
  <div class="flex min-h-0 flex-1 flex-col gap-5 overflow-y-auto">
    <component
      :is="blocks[id].is"
      v-for="id in shown"
      :key="id"
      v-bind="blocks[id].props"
      :class="{ 'mt-auto': id === shown.at(-1) }"
    />
  </div>
</template>
