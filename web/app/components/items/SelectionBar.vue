<script setup lang="ts">
import type { DropdownMenuItem } from '@nuxt/ui';
import type { Item } from '~/types/items';

// The selection mode's part of the page's bar (AppPage, before its Done): the count of the items selected in an
// ItemList and the menu of the actions on them, the same as their context menu (ItemsMenu).
const props = defineProps<{
  items: ((Pick<Item, 'id' | 'title'> & Partial<Pick<Item, 'kind' | 'parent_id'>>) | undefined)[];
}>();

const { icons } = useIcons();
const selection = useSelection();
const { selectionMenu } = useItemMenus();
const selected = computed(() => {
  const ids = new Set(selection.value);
  return props.items.flatMap((item) => (item && ids.has(item.id) ? [{ ...item, kind: item.kind ?? 'note' }] : []));
});
const menu = computed(() => selectionMenu(selected.value, () => (selection.value = [])) as DropdownMenuItem[][]);
</script>

<template>
  <span class="mr-1 shrink-0 text-sm text-muted">{{ $t('folder.selected', selected.length) }}</span>
  <UDropdownMenu :items="menu">
    <IconButton :icon="icons.more" :label="$t('folder.selectionActions')" size="xs" />
  </UDropdownMenu>
</template>
