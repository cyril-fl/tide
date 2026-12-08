<script setup lang="ts">
import type { TagCount } from '~/types/items';

defineProps<{ collapsed?: boolean }>();

const api = useApi();
// Loaded here, not in the panel: it leaves with the rail or the settings' nav, and its lists would go with it.
const { data: pinned } = usePinned();
const { data: recent } = useRecent();
const { data: tagCounts } = useLazyAsyncData('tags', () => api<TagCount[]>('/api/graph'), {
  default: () => [] as TagCount[],
});
</script>

<template>
  <SidebarRail v-if="collapsed" />
  <SidebarPanel v-else :pinned="pinned" :recent="recent" :tag-counts="tagCounts" />
</template>
