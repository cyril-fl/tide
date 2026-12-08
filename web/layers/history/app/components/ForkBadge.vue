<script setup lang="ts">
// A fork's mark beside its title, the title being its original's: the branch icon and its number in the family.
defineProps<{ fork?: number }>();
const { icons } = useIcons();
</script>

<template>
  <span v-if="fork" class="inline-flex shrink-0 items-center gap-1 text-xs" :aria-label="$t('note.fork', { n: fork })">
    <UIcon :name="icons.forkNote" class="size-4" aria-hidden="true" />
    <span aria-hidden="true">{{ fork }}</span>
  </span>
</template>
