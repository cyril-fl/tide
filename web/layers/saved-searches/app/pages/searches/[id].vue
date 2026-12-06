<script setup lang="ts">
import type { SavedSearchResult, User } from '~/types/items';

definePageMeta({ feature: 'savedSearches' });

const { icons } = useIcons();

const route = useRoute();
const id = route.params.id as string;
const api = useApi();
const view = useView();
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
const { backgroundMenu } = useItemMenus();
</script>

<template>
  <ListPreview>
    <AppPage
      :title="search?.name ?? ''"
      :headline="results.length || status === 'success' ? $t('tag.count', results.length) : undefined"
      :crumbs="[{ label: $t('common.notes'), to: '/' }, { label: $t('sidebar.savedSearches') }]"
    >
      <template #actions>
        <ViewToggle />
        <UTooltip v-if="search" :text="$t('common.edit')">
          <UButton
            :icon="icons.rename"
            color="neutral"
            variant="ghost"
            :aria-label="$t('common.edit')"
            @click="editSavedSearch(search)"
          />
        </UTooltip>
        <UTooltip v-if="search" :text="$t('common.delete')">
          <UButton
            :icon="icons.delete"
            color="neutral"
            variant="ghost"
            :aria-label="$t('common.delete')"
            @click="removeSavedSearch(search)"
          />
        </UTooltip>
      </template>
      <ItemsMenu selectable :items="results" :background="backgroundMenu()">
        <div class="flex flex-1 flex-col p-4 sm:p-8">
          <ItemList v-if="results.length" :items="results" :grid="view === 'grid'" :load="load" undated selectable />
          <UEmpty
            v-else-if="error"
            :icon="icons.search"
            :title="$t('search.saved.notFound')"
            :description="$t('search.saved.notFoundDescription')"
            :actions="[
              { label: $t('common.backToNotes'), icon: icons.home, color: 'neutral', variant: 'subtle', to: '/' },
            ]"
          />
          <UEmpty
            v-else-if="status === 'success'"
            :icon="icons.searchEmpty"
            :title="$t('search.saved.empty')"
            :description="$t('search.saved.emptyDescription')"
          />
        </div>
      </ItemsMenu>
      <template #footer>
        <SelectionBar :items="results" />
      </template>
    </AppPage>
  </ListPreview>
</template>
