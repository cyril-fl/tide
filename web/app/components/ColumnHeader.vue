<script setup lang="ts">
// A column header of a list: its label, and the arrow after it sorts.
const props = defineProps<{
  label: string;
  sorted: false | 'asc' | 'desc';
}>();
const emit = defineEmits<{ sort: [] }>();
const { t } = useI18n();
const { icons } = useIcons();
</script>

<template>
  <div class="flex min-w-0 items-center gap-0.5">
    <span class="truncate px-2 font-medium">{{ label }}</span>
    <UButton
      :color="sorted ? 'primary' : 'neutral'"
      variant="ghost"
      size="xs"
      :class="!sorted && 'text-dimmed'"
      :icon="sorted === 'asc' ? icons.ascending : sorted === 'desc' ? icons.descending : icons.sort"
      :aria-label="`${t('folder.sortBy')} ${props.label}`"
      @click="emit('sort')"
    />
  </div>
</template>
