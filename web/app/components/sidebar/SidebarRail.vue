<script setup lang="ts">
// The sidebar reduced to a rail of icons: it never leaves the screen.
const { shortcuts } = useShortcuts();
const { icons } = useIcons();
const { searchOpen, railLinks, themeToggle } = useSidebarNav();
</script>

<template>
  <nav class="flex h-full flex-col items-center gap-1 py-2" :aria-label="$t('common.navigation')">
    <SidebarAccount rail />
    <IconButton
      :icon="icons.search"
      :label="$t('common.search')"
      :kbds="shortcuts.search"
      side="right"
      @click="searchOpen = true"
    />
    <SidebarLink v-for="link in railLinks" :key="link.label" v-bind="link" rail />
    <div class="mt-auto flex flex-col items-center gap-1 border-t border-default pt-2">
      <SidebarLink :icon="icons.trash" :label="$t('common.trash')" to="/trash" rail />
      <IconButton
        v-if="themeToggle"
        :icon="themeToggle.icon"
        :label="themeToggle.label"
        side="right"
        @click="themeToggle.toggle"
      />
      <UTooltip :text="$t('sidebar.expand')" :kbds="shortcuts.toggleSidebar" :content="{ side: 'right' }">
        <UDashboardSidebarCollapse color="neutral" variant="ghost" />
      </UTooltip>
    </div>
  </nav>
</template>
