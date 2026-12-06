<script setup lang="ts">
import type { Item } from '~/types/items';

// The actions on the items selected in an ItemList, in the page's footer: move, export, delete, clear. In the selection
// mode (useSelecting) it stays while nothing is checked, and Done leaves the mode.
const props = defineProps<{
  items: ((Pick<Item, 'id'> & { kind?: Item['kind']; path?: string }) | undefined)[];
  /** The folder listed (null: the root), where the items come from; without it (a tag, a search), each item's parent is read from its path. */
  from?: string | null;
}>();

const { icons } = useIcons();
const { moveItem, removeItems, exportItems } = useItems();
const selection = useSelection();
const selecting = useSelecting();
// An action done or the selection cleared leaves the mode as well.
function clear() {
  selection.value = [];
  selecting.value = false;
}
const selected = computed(() => {
  const ids = new Set(selection.value);
  return props.items.flatMap((item) => (item && ids.has(item.id) ? [{ ...item, kind: item.kind ?? 'note' }] : []));
});

// A selected folder cannot go into itself: it is not offered.
const destinations = useDestinations(() => selection.value);
const all = useDestinations();

// Where each item goes back on undo. TODO: matches folders by path like PathNav, a folder name holding '/' goes back to
// the root; ask the API for the parents if that matters.
function origins() {
  if (props.from !== undefined) return props.from;
  const byPath = new Map(all.value.map((folder) => [folder.label, folder.value]));
  return Object.fromEntries(
    selected.value.map((item) => {
      const parent = byPath.get(item.path?.slice(0, item.path.lastIndexOf('/')) ?? '');
      return [item.id, parent && parent !== ROOT ? parent : null];
    }),
  );
}

const moving = ref(false);
const folders = computed(() =>
  destinations.value.map((folder) => ({
    label: folder.label,
    icon: icons.folder,
    onSelect: async () => {
      moving.value = false;
      await moveItem(
        selected.value.map((item) => item.id),
        folder.value === ROOT ? null : folder.value,
        origins(),
      );
      clear();
    },
  })),
);

async function remove() {
  await removeItems(selected.value);
  clear();
}
</script>

<template>
  <template v-if="selected.length || selecting">
    <span class="ml-auto shrink-0">{{ $t('folder.selected', selected.length) }}</span>
    <UPopover v-model:open="moving">
      <UTooltip :text="$t('folder.moveTo')">
        <UButton
          :icon="icons.move"
          :disabled="!selected.length"
          color="neutral"
          variant="ghost"
          size="xs"
          :aria-label="$t('folder.moveTo')"
        />
      </UTooltip>
      <template #content>
        <UCommandPalette
          :groups="[{ id: 'folders', items: folders }]"
          :placeholder="$t('folder.moveToPlaceholder')"
          class="max-h-72 w-72"
        />
      </template>
    </UPopover>
    <UTooltip :text="$t('settings.export')">
      <UButton
        :icon="icons.export"
        :disabled="!selected.length"
        color="neutral"
        variant="ghost"
        size="xs"
        :aria-label="$t('settings.export')"
        @click="exportItems(selection)"
      />
    </UTooltip>
    <UTooltip :text="$t('common.delete')">
      <UButton
        :icon="icons.delete"
        :disabled="!selected.length"
        color="error"
        variant="ghost"
        size="xs"
        :aria-label="$t('common.delete')"
        @click="remove"
      />
    </UTooltip>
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
