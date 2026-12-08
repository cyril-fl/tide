<script setup lang="ts">
import type { SavedSearchResult, User } from '~/types/items';

definePageMeta({ feature: 'savedSearches' });

const { icons } = useIcons();

const route = useRoute();
const id = route.params.id as string;
const api = useApi();
const { editSavedSearch, removeSavedSearch } = useSavedSearches();

const {
  items: results,
  status,
  error,
  load,
} = usePages(`search:${id}`, (query, onResponse) =>
  api<SavedSearchResult[]>(`/api/searches/${id}`, { query, onResponse, quiet: true, timeout: API_SLOW }),
);
const search = computed(() => useNuxtData<User>('me').data.value?.saved_searches.find((s) => s.id === id));
useHead({ title: () => search.value?.name ?? '' });
</script>

<template>
  <ItemsPage
    :title="search?.name ?? ''"
    :headline="results.length || status === 'success' ? $t('tag.count', results.length) : undefined"
    :crumbs="[{ label: $t('common.notes'), to: '/' }, { label: $t('sidebar.savedSearches') }]"
    :items="results"
    :load="load"
    undated
  >
    <template #actions>
      <IconButton v-if="search" :icon="icons.rename" :label="$t('common.edit')" @click="editSavedSearch(search)" />
      <IconButton v-if="search" :icon="icons.delete" :label="$t('common.delete')" @click="removeSavedSearch(search)" />
    </template>
    <template #empty>
      <UEmpty
        v-if="error"
        :icon="icons.search"
        :title="$t('search.saved.notFound')"
        :description="$t('search.saved.notFoundDescription')"
        :actions="[{ label: $t('common.backToNotes'), icon: icons.home, color: 'neutral', variant: 'subtle', to: '/' }]"
      />
      <UEmpty
        v-else-if="status === 'success'"
        :icon="icons.searchEmpty"
        :title="$t('search.saved.empty')"
        :description="$t('search.saved.emptyDescription')"
      />
    </template>
  </ItemsPage>
</template>
