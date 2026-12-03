<script setup lang="ts">
import type { Item } from '~/types/items';

const { icons } = useIcons();

// subtitle: the folder's own path, the footer's breadcrumb leads to its parents.
const props = defineProps<{ folderId?: string; title: string; subtitle?: string }>();

const { createFolder } = useItems();
const { backgroundMenu } = useItemMenus();
const view = useView();
const grid = computed(() => view.value === 'grid');
// Folders or notes only, from the footer's menu, in the list and the mosaic alike.
const kind = ref<Item['kind']>();
const { items, status, load } = useFolderPages(props.folderId, kind);

const sort = useSort();

const panel = useTemplateRef('panel');
const isOver = useDropFolder(panel, () => props.folderId ?? null);
// A long press on a row starts both its menu and this one, which Reka opens last, on top: this one leaves rows alone.
const menuOpen = ref(false);
let onItem = false;
const press = (event: PointerEvent) => (onItem = !!(event.target as Element).closest('a'));
</script>

<template>
  <ListPreview>
    <AppPage :title="title" :path="subtitle?.slice(0, subtitle.lastIndexOf('/'))">
      <template #actions>
        <ViewToggle />
        <UTooltip :text="$t('common.newFolder')">
          <UButton
            :icon="icons.folderAdd"
            color="neutral"
            variant="ghost"
            :aria-label="$t('common.newFolder')"
            @click="createFolder(folderId)"
          />
        </UTooltip>
        <UTooltip :text="$t('common.newNote')">
          <UButton
            :icon="icons.noteAdd"
            color="neutral"
            variant="ghost"
            :aria-label="$t('common.newNote')"
            :to="newNotePath(folderId)"
          />
        </UTooltip>
      </template>
      <UContextMenu
        :open="menuOpen"
        :items="backgroundMenu(folderId ? { id: folderId, kind: 'folder', title, path: subtitle } : undefined)"
        @update:open="(open) => (menuOpen = open && !onItem)"
      >
        <div
          ref="panel"
          class="flex flex-1 flex-col p-4 transition-shadow duration-150 sm:p-8"
          :class="{ 'ring-2 ring-inset ring-primary/40': isOver }"
          @pointerdown.capture="press"
        >
          <div v-if="!grid && items.length" class="flex h-9 items-center gap-2 border-b border-default px-2 text-xs">
            <ColumnHeader
              class="flex-1"
              :label="$t('folder.sortTitle')"
              :sorted="sortOf(sort, 'title')"
              @sort="sort = cycleSort(sort, 'title')"
            />
            <div class="date-column flex justify-end @max-lg:hidden">
              <ColumnHeader
                :label="$t('folder.created')"
                :sorted="sortOf(sort, 'created')"
                @sort="sort = cycleSort(sort, 'created')"
              />
            </div>
            <div class="date-column flex justify-end">
              <ColumnHeader
                :label="$t('folder.updated')"
                :sorted="sortOf(sort, 'updated')"
                @sort="sort = cycleSort(sort, 'updated')"
              />
            </div>
          </div>
          <ItemList v-if="items.length" :items="items" :grid="grid" :columns="!grid" :load="load" selectable />
          <p v-else-if="kind && status === 'success'" class="py-6 text-center text-sm text-muted">
            {{ $t('folder.noMatch') }}
          </p>
          <UEmpty
            v-else-if="status === 'success'"
            :icon="icons.folderEmpty"
            :title="$t('folder.empty')"
            :description="$t('folder.emptyDescription')"
            :actions="[
              { label: $t('common.newNote'), icon: icons.noteAdd, to: newNotePath(folderId) },
              {
                label: $t('common.newFolder'),
                icon: icons.folderAdd,
                color: 'neutral',
                variant: 'subtle',
                onClick: () => createFolder(folderId),
              },
            ]"
          />
        </div>
      </UContextMenu>
      <template #footer>
        <!-- Like the editor's footer: the path on the left, the tools on the right, the selection's before the menu. -->
        <div class="ml-auto flex shrink-0 items-center gap-2">
          <SelectionBar :items="items" :from="folderId ?? null" />
          <SortMenu v-model:kind="kind" typed size="xs" />
        </div>
      </template>
    </AppPage>
  </ListPreview>
</template>
