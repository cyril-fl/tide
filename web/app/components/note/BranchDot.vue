<script setup lang="ts">
// The state of a fork against its original (branchState), a dot with its meaning as tooltip; nothing when in step.
const props = defineProps<{ branch?: { changed?: boolean; behind?: boolean } }>();
const state = computed(() => branchState(props.branch));
</script>

<template>
  <UTooltip v-if="state" :text="$t(state.label)">
    <span class="size-2 shrink-0 rounded-full" :class="state.dot" :aria-label="$t(state.label)" />
  </UTooltip>
</template>
