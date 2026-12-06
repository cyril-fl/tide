<script setup lang="ts">
import type { Item } from '~/types/items';

// The count of the items selected in an ItemList, in the page's footer, and the button that clears them: the actions
// on them are in their context menu (ItemsMenu). In the selection mode (useSelecting) it stays while nothing is
// checked, and Done leaves the mode.
const props = defineProps<{ items: (Pick<Item, 'id'> | undefined)[] }>();

const { icons } = useIcons();
const selection = useSelection();
const selecting = useSelecting();
function clear() {
  selection.value = [];
  selecting.value = false;
}
const count = computed(() => {
  const ids = new Set(selection.value);
  return props.items.filter((item) => item && ids.has(item.id)).length;
});
</script>

<template>
  <template v-if="count || selecting">
    <span class="ml-auto shrink-0">{{ $t('folder.selected', count) }}</span>
    <UButton v-if="selecting" :label="$t('folder.done')" color="primary" variant="soft" size="xs" @click="clear" />
    <UTooltip v-else :text="$t('folder.clearSelection')" :kbds="['esc']">
      <UButton
        :icon="icons.close"
        color="neutral"
        variant="ghost"
        size="xs"
        :aria-label="$t('folder.clearSelection')"
        @click="clear"
      />
    </UTooltip>
  </template>
</template>
