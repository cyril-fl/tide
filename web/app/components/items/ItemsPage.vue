<script setup lang="ts">
import type { Item } from '~/types/items';

// A page that lists items read by pages (search, tag, smart folder): the preview beside, the view toggle before the
// page's own actions, the background menu and the selection. A folder has its columns and its drop: FolderView.
defineProps<{
  title: string;
  headline?: string;
  crumbs?: { label: string; to?: string }[];
  // A hole stands for an item of a page not read yet.
  items: ((Pick<Item, 'id' | 'title'> & { kind?: Item['kind']; path?: string }) | undefined)[];
  load: (from: number, to: number) => unknown;
  /** The items carry no dates (ItemList). */
  undated?: boolean;
}>();

const view = useView();
const { backgroundMenu } = useItemMenus();
</script>

<template>
  <ListPreview>
    <AppPage :title="title" :headline="headline" :crumbs="crumbs">
      <template #actions>
        <ViewToggle />
        <slot name="actions" />
      </template>
      <ItemsMenu selectable :items="items" :background="backgroundMenu()">
        <div class="flex flex-1 flex-col p-4 sm:p-8">
          <ItemList
            v-if="items.length"
            :items="items"
            :grid="view === 'grid'"
            :load="load"
            :undated="undated"
            selectable
          />
          <slot v-else name="empty" />
        </div>
      </ItemsMenu>
      <template #selection>
        <SelectionBar :items="items" />
      </template>
    </AppPage>
  </ListPreview>
</template>
