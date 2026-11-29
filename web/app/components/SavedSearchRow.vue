<script setup lang="ts">
import type { SavedSearch } from '~/types/items';

const { icons } = useIcons();
const props = defineProps<{ search: SavedSearch; all: SavedSearch[] }>();
const route = useRoute();

const { savedSearchMenu, reorderSavedSearch } = useSavedSearches();

const row = useTemplateRef('row');
useReorderItem(row, () => props.search.id);
const isOver = useDropReorder(row, () => props.search.id, reorderSavedSearch);

// Like a folder of the tree: closed at first, kept open across pages, opened by a drag held over it.
const open = useState(`open:${props.search.id}`, () => false);
const children = computed(() => props.all.filter((s) => s.parent_id === props.search.id));
const { start, stop } = useTimeoutFn(() => (open.value = true), 600, { immediate: false });
watch(isOver, (over) => (over && props.search.group ? start() : stop()));
</script>

<template>
  <UContextMenu :items="savedSearchMenu(search)">
    <div ref="row" class="row" :class="{ 'row-active': route.params.id === search.id, 'row-over': isOver }">
      <!-- A group has no page: its row opens and closes it. -->
      <button
        v-if="search.group"
        type="button"
        class="flex min-w-0 flex-1 items-center gap-2 self-stretch"
        :aria-expanded="open"
        @click="open = !open"
      >
        <UIcon :name="icons.savedGroup" class="size-4 shrink-0" :class="isOver ? 'text-inverted' : 'text-primary'" />
        <span class="truncate">{{ search.name }}</span>
      </button>
      <NuxtLink
        v-else
        :to="`/searches/${search.id}`"
        draggable="false"
        class="flex min-w-0 flex-1 items-center gap-2 self-stretch"
      >
        <UIcon :name="icons.savedSearch" class="size-4 shrink-0" :class="isOver ? 'text-inverted' : 'text-primary'" />
        <span class="truncate">{{ search.name }}</span>
      </NuxtLink>
      <UButton
        v-if="search.group && children.length"
        :icon="icons.chevronRight"
        color="neutral"
        variant="link"
        class="size-5 shrink-0 justify-center p-0"
        :ui="{ leadingIcon: `size-3.5 transition-transform duration-150 ${open ? 'rotate-90' : ''}` }"
        :aria-label="open ? $t('items.collapse') : $t('items.expand')"
        :aria-expanded="open"
        @click="open = !open"
      />
    </div>
  </UContextMenu>
  <ul v-if="search.group && open && children.length" class="ml-3">
    <li v-for="child in children" :key="child.id">
      <SavedSearchRow :search="child" :all="all" />
    </li>
  </ul>
</template>
