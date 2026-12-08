<script setup lang="ts">
import type { User } from '~/types/items';

const { icons } = useIcons();
const { has } = usePlan();
const { addSavedSearch } = useSavedSearches();
const { data: me } = useNuxtData<User>('me');
const all = computed(() => me.value?.saved_searches ?? []);
</script>

<template>
  <SidebarBlock v-if="has('savedSearches')" :title="$t('sidebar.savedSearches')">
    <template #action>
      <IconButton :icon="icons.add" :label="$t('search.saved.addInside')" size="xs" @click="addSavedSearch()" />
    </template>
    <ul>
      <li v-for="search in all.filter((s) => !s.parent_id)" :key="search.id">
        <SavedSearchRow :search="search" :all="all" />
      </li>
    </ul>
  </SidebarBlock>
</template>
