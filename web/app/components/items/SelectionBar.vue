<script setup lang="ts">
import type { Item } from '~/types/items';

// The selection mode's part of the page's bar (AppPage, before its Done): the count of the items selected in an
// ItemList and their tags, notes only; the other actions are in their context menu (ItemsMenu).
const props = defineProps<{
  items: ((Pick<Item, 'id' | 'title'> & Partial<Pick<Item, 'kind' | 'parent_id'>>) | undefined)[];
}>();

const { icons } = useIcons();
const selection = useSelection();
const { editTags } = useDialogs();
const selected = computed(() => {
  const ids = new Set(selection.value);
  return props.items.filter((item) => item && ids.has(item.id));
});
const notes = computed(() =>
  selected.value.filter((item) => (item?.kind ?? 'note') === 'note').map((item) => item!.id),
);
</script>

<template>
  <span class="mr-1 shrink-0 text-sm text-muted">{{ $t('folder.selected', selected.length) }}</span>
  <IconButton
    :icon="icons.tag"
    :label="$t('tag.editTitle')"
    size="xs"
    :disabled="!notes.length || notes.length < selected.length"
    @click="editTags(notes)"
  />
</template>
