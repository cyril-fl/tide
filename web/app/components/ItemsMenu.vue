<script setup lang="ts">
import type { ContextMenuItem } from '@nuxt/ui';
import type { MenuItem } from '~/composables/useItems';

// The one context menu of a list's panel: an item's (ItemList's rows carry data-id) or, elsewhere, the background's.
// A menu per row nested in the panel's opened both on a long press, the panel's on top, taking the row's taps.
type Row = Omit<MenuItem, 'kind'> & Partial<Pick<MenuItem, 'kind'>>;
const props = defineProps<{
  items: (Row | undefined)[];
  background?: ContextMenuItem[][];
}>();

const { itemMenu } = useItemMenus();
const id = ref<string>();
const menu = computed(() => {
  const row = id.value ? props.items.find((item) => item?.id === id.value) : undefined;
  return row ? itemMenu({ ...row, kind: row.kind ?? 'note' }) : (props.background ?? []);
});
// Set before Reka opens: it opens after a nextTick (right click) or a delay (long press).
const aim = (event: Event) => (id.value = (event.target as Element).closest<HTMLElement>('[data-id]')?.dataset.id);

// Nothing to offer there (no background): no empty menu.
const open = ref(false);
</script>

<template>
  <UContextMenu :open="open" :items="menu" @update:open="(value) => (open = value && menu.length > 0)">
    <div class="contents" @pointerdown.capture="aim" @contextmenu.capture="aim">
      <slot />
    </div>
  </UContextMenu>
</template>
