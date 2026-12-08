<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router';
import type { TagFilter } from '~/utils/tagFilter';

/** The tags as chips: soft when off, solid when included, red and struck when excluded (utils/tagFilter.ts). */
const props = defineProps<{ tags: string[]; filter: TagFilter; to?: (value: string) => RouteLocationRaw }>();
const emit = defineEmits<{ pick: [value: string] }>();

const { tagMenu } = useItemMenus();
const included = (value: string) => props.filter.and.includes(value);
const excluded = (value: string) => props.filter.not.includes(value);
</script>

<template>
  <div class="flex flex-wrap gap-1.5">
    <UContextMenu v-for="tag in tags" :key="tag" :items="tagMenu(tag)">
      <UButton
        :to="to?.(tag)"
        :label="`#${tag}`"
        size="xs"
        :color="excluded(tag) ? 'error' : 'primary'"
        :variant="included(tag) ? 'solid' : 'soft'"
        :aria-pressed="included(tag) || excluded(tag)"
        class="max-w-full font-normal"
        :class="{ 'line-through': excluded(tag) }"
        :ui="{ label: 'truncate' }"
        @click="emit('pick', tag)"
      />
    </UContextMenu>
  </div>
</template>
