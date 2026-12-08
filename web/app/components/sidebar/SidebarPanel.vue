<script setup lang="ts">
import type { Pinned, Recent, TagCount } from '~/types/items';

// The sidebar open: the account and the search, the settings' nav or the notes' sections, the trash.
defineProps<{ pinned: Pinned[]; recent: Recent[]; tagCounts: TagCount[] }>();
const { shortcuts } = useShortcuts();
const { icons } = useIcons();
const { has, searchOpen, settingsNav, settingsLinks, newNote, themeToggle } = useSidebarNav();
</script>

<template>
  <nav class="flex h-full flex-col gap-4 px-4 pt-4 pb-2" :aria-label="$t('common.navigation')">
    <div class="flex items-center gap-1">
      <SidebarAccount />
      <UButton
        :icon="icons.search"
        :label="$t('common.search')"
        color="neutral"
        variant="soft"
        size="sm"
        block
        class="min-w-0 flex-1 justify-start text-muted"
        @click="searchOpen = true"
      >
        <template #trailing>
          <span class="ms-auto flex gap-1">
            <UKbd v-for="kbd in shortcuts.search" :key="kbd" :value="kbd" size="sm" />
          </span>
        </template>
      </UButton>
    </div>

    <div v-if="settingsNav" class="min-h-0 flex-1 overflow-y-auto">
      <!-- Sized like the rows of the notes' sidebar it replaces. -->
      <UNavigationMenu
        :items="[[{ label: $t('common.settings'), type: 'label' }, ...settingsLinks]]"
        orientation="vertical"
        :ui="{
          link: 'h-8 px-2',
          linkLeadingIcon: 'size-4',
          label: 'px-2 pt-4 pb-1 text-xs font-medium text-muted',
          separator: 'hidden',
        }"
      />
    </div>
    <template v-else>
      <!-- Above the scrolling area, so a long folder tree never hides it. -->
      <SidebarLink
        v-if="has('graph')"
        :icon="icons.graph"
        :label="$t('common.graph')"
        to="/graph"
        class="-mt-2 font-medium"
      />
      <SidebarLink
        v-if="has('newNoteButton')"
        :icon="icons.noteAdd"
        :label="$t('common.newNote')"
        :to="newNote"
        :active="false"
        class="-mt-4 font-medium"
      />

      <SidebarSections :pinned="pinned" :recent="recent" :tag-counts="tagCounts" />
    </template>

    <div class="flex items-center justify-between border-t border-default pt-2">
      <SidebarLink :icon="icons.trash" :label="$t('common.trash')" to="/trash" class="flex-1" />
      <IconButton
        v-if="themeToggle"
        :icon="themeToggle.icon"
        :label="themeToggle.label"
        size="sm"
        @click="themeToggle.toggle"
      />
      <UTooltip :text="$t('sidebar.collapse')" :kbds="shortcuts.toggleSidebar">
        <UDashboardSidebarCollapse color="neutral" variant="ghost" size="sm" class="hidden lg:inline-flex" />
      </UTooltip>
    </div>
  </nav>
</template>
