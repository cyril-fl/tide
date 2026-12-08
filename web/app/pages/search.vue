<script setup lang="ts">
import type { Match } from '~/types/items';

const { icons } = useIcons();

const route = useRoute();
const api = useApi();

const q = computed(() => (typeof route.query.q === 'string' ? route.query.q : ''));

const {
  items: matches,
  status,
  load,
} = usePages(
  () => `search:q:${q.value}`,
  (query, onResponse) =>
    q.value.trim()
      ? api<Match[]>('/api/search', { query: { q: q.value, ...query }, onResponse, timeout: API_SLOW })
      : Promise.resolve([]),
);
</script>

<template>
  <ItemsPage :title="$t('search.title')" :headline="q" :items="matches" :load="load">
    <template #empty>
      <UEmpty
        v-if="status !== 'pending'"
        :icon="icons.searchEmpty"
        :title="q.trim() ? $t('search.noResult') : $t('search.empty')"
        :description="q.trim() ? $t('search.noResultDescription', { q }) : $t('search.emptyDescription')"
      />
    </template>
  </ItemsPage>
</template>
