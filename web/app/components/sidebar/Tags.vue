<script setup lang="ts">
import type { TagCount } from '~/types/items';

const props = defineProps<{ tagCounts: TagCount[] }>();

const { icons } = useIcons();
const { locale } = useI18n();
const route = useRoute();
// The API gives the most used first (the editor's suggestions want that), the sidebar reads them by name.
const tags = computed(() =>
  props.tagCounts.map((tag) => tag.value).toSorted((a, b) => a.localeCompare(b, locale.value)),
);
// On a tag page, a click on a tag includes it, excludes it, then leaves it (utils/tagFilter.ts).
const tagFilter = computed(() => readTagFilter(route));
</script>

<template>
  <SidebarBlock v-if="tags.length" :title="$t('common.tags')">
    <!-- Always there, so selecting a tag moves nothing. -->
    <template #action>
      <IconButton
        :icon="icons.reset"
        :label="$t('sidebar.resetTags')"
        size="xs"
        :disabled="!tagFilter.and.length && !tagFilter.not.length"
        @click="navigateTo('/')"
      />
    </template>
    <TagCloud
      :tags="tags"
      :filter="tagFilter"
      :to="(tag) => tagFilterPath(nextTagFilter(tagFilter, tag))"
      class="px-2"
    />
  </SidebarBlock>
</template>
