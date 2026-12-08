<script setup lang="ts">
import type { TagCount } from '~/types/items';

const props = defineProps<{ tagCounts: TagCount[] }>();

const { icons } = useIcons();
const { locale } = useI18n();
const route = useRoute();
const { tagMenu } = useItemMenus();
// The API gives the most used first (the editor's suggestions want that), the sidebar reads them by name.
const tags = computed(() => props.tagCounts.toSorted((a, b) => a.value.localeCompare(b.value, locale.value)));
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
    <div class="flex flex-wrap gap-1.5 px-2">
      <UContextMenu v-for="tag in tags" :key="tag.value" :items="tagMenu(tag.value)">
        <UButton
          :to="tagFilterPath(nextTagFilter(tagFilter, tag.value))"
          :label="`#${tag.value}`"
          size="xs"
          :color="tagFilter.not.includes(tag.value) ? 'error' : 'primary'"
          :variant="tagFilter.and.includes(tag.value) ? 'solid' : 'soft'"
          :aria-pressed="tagFilter.and.includes(tag.value) || tagFilter.not.includes(tag.value)"
          class="max-w-full font-normal"
          :class="{ 'line-through': tagFilter.not.includes(tag.value) }"
          :ui="{ label: 'truncate' }"
        />
      </UContextMenu>
    </div>
  </SidebarBlock>
</template>
