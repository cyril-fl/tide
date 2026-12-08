<script setup lang="ts" generic="T">
// A list of the settings (snippets, skills, saved searches): its heading, its actions and the one add button, its rows
// by page, a line when it is empty. Each row is the caller's <li>.
const props = defineProps<{
  title: string;
  description: string;
  empty: string;
  items: T[];
  keyOf: (item: T) => string;
  loaded: boolean;
}>();
defineSlots<{ actions(): unknown; item(props: { item: T }): unknown }>();
defineEmits<{ add: [] }>();

const { icons } = useIcons();
const perPage = 10;
const page = ref(1);
const paged = computed(() => props.items.slice((page.value - 1) * perPage, page.value * perPage));
// A deletion can leave the page past the last one.
watch(
  () => Math.ceil(props.items.length / perPage),
  (pages) => (page.value = Math.min(page.value, Math.max(pages, 1))),
);
</script>

<template>
  <ul class="divide-y divide-default rounded-lg border border-default">
    <li class="flex flex-wrap items-center gap-4 px-4 py-3">
      <div class="flex-1 basis-48">
        <p class="text-sm">{{ title }}</p>
        <p class="text-xs text-muted">{{ description }}</p>
      </div>
      <!-- One group, so on a phone the controls wrap together under the text. -->
      <div class="flex items-center gap-1">
        <slot name="actions" />
        <!-- The same visible label on every list; the name says which, for a screen reader and the tests. -->
        <UButton
          :label="$t('common.add')"
          :aria-label="$t('settings.addTo', { list: title.toLocaleLowerCase() })"
          :ui="{ label: 'max-sm:sr-only' }"
          :icon="icons.add"
          color="neutral"
          variant="outline"
          :disabled="!loaded"
          class="ms-1"
          @click="$emit('add')"
        />
      </div>
    </li>
    <template v-for="item in paged" :key="keyOf(item)">
      <slot name="item" :item="item" />
    </template>
    <li v-if="loaded && !items.length" class="px-4 py-3 text-xs text-muted">{{ empty }}</li>
    <li v-if="items.length > perPage" class="flex justify-center px-4 py-2">
      <UPagination v-model:page="page" :total="items.length" :items-per-page="perPage" size="sm" />
    </li>
  </ul>
</template>
