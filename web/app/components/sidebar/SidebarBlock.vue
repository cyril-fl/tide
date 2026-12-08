<script setup lang="ts">
// A section of the sidebar: its title, a button beside it (the action slot), its content.
defineProps<{ title: string }>();
</script>

<template>
  <section>
    <div v-if="$slots.action" class="flex items-center justify-between ps-2">
      <h2 class="text-xs font-medium text-muted">{{ title }}</h2>
      <slot name="action" />
    </div>
    <h2 v-else class="px-2 pb-1 text-xs font-medium text-muted">{{ title }}</h2>
    <slot />
  </section>
</template>
