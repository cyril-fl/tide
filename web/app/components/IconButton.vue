<script setup lang="ts">
// An icon button with its tooltip: neutral and ghost unless told otherwise, the rest goes to the UButton.
// label names the button; tooltip only when it says something else (a toggle keeps its name, see aria-pressed).
defineOptions({ inheritAttrs: false });
defineProps<{ icon: string; label: string; tooltip?: string; kbds?: string[]; side?: 'right' }>();
</script>

<template>
  <UTooltip :text="tooltip ?? label" :kbds="kbds" :content="side && { side }">
    <UButton :icon="icon" color="neutral" variant="ghost" :aria-label="label" v-bind="$attrs" />
  </UTooltip>
</template>
