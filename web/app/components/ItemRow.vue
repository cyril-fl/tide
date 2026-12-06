<script setup lang="ts">
import type { Item } from '~/types/items';

const { icons } = useIcons();

// columns: a row shows its creation and its last change apart, under the headers of FolderView.
// detail: muted after a row's title, where its note is (a tag's, a search's) or what matched.
// checkable: the selection mode's checkbox before the icon, where a finger starts the lasso (useLasso).
const props = defineProps<{
  item: Item;
  selected?: boolean;
  previewed?: boolean;
  columns?: boolean;
  detail?: string;
  checkable?: boolean;
}>();

const link = useTemplateRef('link');
const { isFolder, pinned, to, isOver, format, date } = useItemLink(link, () => props.item);
</script>

<template>
  <NuxtLink
    ref="link"
    :to="to"
    class="row h-9"
    :class="{
      'row-over': isOver,
      'row-selected': selected && !isOver,
      'row-previewed': previewed && !selected && !isOver,
    }"
  >
    <span v-if="checkable" data-check class="-my-2 -ml-2 flex shrink-0 p-2">
      <UCheckbox
        :model-value="selected"
        :ui="{ base: 'bg-default/60 backdrop-blur-sm' }"
        tabindex="-1"
        aria-hidden="true"
        class="pointer-events-none"
      />
    </span>
    <UIcon
      :name="isFolder ? icons.folder : icons.note"
      class="size-4 shrink-0"
      :class="isOver ? 'text-inverted' : isFolder || selected ? 'text-primary' : 'text-muted'"
    />
    <span class="truncate">{{ displayTitle(item.title, $t('untitled')) }}</span>
    <UIcon
      v-if="pinned"
      :name="icons.pin"
      :aria-label="$t('note.pinned')"
      class="size-3.5 shrink-0"
      :class="isOver ? 'text-inverted' : 'text-muted'"
    />
    <UIcon
      v-if="item.readonly"
      :name="icons.lock"
      :aria-label="$t('note.readonly')"
      class="size-3.5 shrink-0"
      :class="isOver ? 'text-inverted' : 'text-muted'"
    />
    <span v-if="detail && !columns" class="min-w-0 truncate text-xs" :class="isOver ? 'text-inverted' : 'text-muted'">
      {{ detail }}
    </span>
    <template v-if="columns">
      <span class="date-column ml-auto @max-lg:hidden" :class="isOver ? 'text-inverted' : 'text-muted'">
        {{ format(item.created_at) }}
      </span>
      <span class="date-column @max-lg:ml-auto" :class="isOver ? 'text-inverted' : 'text-muted'">{{ date }}</span>
    </template>
    <span v-else class="ml-auto shrink-0 pl-4 text-xs" :class="isOver ? 'text-inverted' : 'text-muted'">{{
      date
    }}</span>
  </NuxtLink>
</template>
