<script setup lang="ts">
import type { Match } from '~/types/items';

const { icons } = useIcons();

const route = useRoute();
const api = useApi();
const view = useView();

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
const { backgroundMenu } = useItemMenus();
</script>

<template>
  <ListPreview>
    <AppPage :title="$t('search.title')" :headline="q">
      <template #actions>
        <ViewToggle />
      </template>
      <ItemsMenu selectable :items="matches" :background="backgroundMenu()">
        <div class="flex flex-1 flex-col p-4 sm:p-8">
          <ItemList v-if="matches.length" :items="matches" :grid="view === 'grid'" :load="load" selectable />
          <UEmpty
            v-else-if="status !== 'pending'"
            :icon="icons.searchEmpty"
            :title="q.trim() ? $t('search.noResult') : $t('search.empty')"
            :description="q.trim() ? $t('search.noResultDescription', { q }) : $t('search.emptyDescription')"
          />
        </div>
      </ItemsMenu>
      <template #footer>
        <SelectionBar :items="matches" />
      </template>
    </AppPage>
  </ListPreview>
</template>
