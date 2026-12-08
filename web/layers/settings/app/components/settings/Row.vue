<script setup lang="ts">
// A setting: its name and description (the i18n keys `name` and `${name}Description`), the control beside them, under
// them on a phone. danger: a box of its own, for what cannot be undone. flush: no side padding, outside a box.
defineProps<{ name: string; danger?: boolean; flush?: boolean }>();
</script>

<template>
  <component
    :is="danger ? 'div' : 'li'"
    class="flex flex-wrap items-center gap-4 py-2"
    :class="{ 'px-4': !flush, 'rounded-lg border border-error/25 bg-error/5': danger }"
  >
    <slot name="leading" />
    <div class="flex-1 basis-48">
      <p class="text-sm">{{ $t(name) }}</p>
      <p class="text-xs text-muted">{{ $t(`${name}Description`) }}</p>
    </div>
    <slot />
  </component>
</template>
