<script setup lang="ts">
// The app's one context menu: what it offers comes from the zone under the pointer (v-context-menu).
const anchor = useTemplateRef<HTMLElement>('anchor');
const { items } = useContextMenuHost(anchor);
</script>

<template>
  <UContextMenu :items="items">
    <span ref="anchor" aria-hidden="true" class="fixed top-0 left-0 size-0" />
  </UContextMenu>
</template>
