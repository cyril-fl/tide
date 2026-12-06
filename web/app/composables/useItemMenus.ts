import type { ContextMenuItem } from '@nuxt/ui';
import type { Pinned } from '~/types/items';
import type { MenuItem } from './useItems';

/** The context menus of items and tags, the same wherever they show. */
export function useItemMenus() {
  const { pickFolder } = useDialogs();
  const { icons } = useIcons();
  const { t } = useI18n();
  const { openMenu } = useSplit();
  const { has } = usePlan();
  const { createFolder, renameFolder, removeItem, removeItems, moveItem, pinItem, lockItem, exportItems } = useItems();
  const { renameTag, removeTag } = useTagChanges();
  const { shareItem, copy, parentOf, copyMenu } = useItemCopy();

  /** What right-clicking the empty part of a folder's page offers; no folder at the root. */
  function backgroundMenu(folder?: MenuItem): ContextMenuItem[][] {
    const sort = useSort();
    const sorts = (['title', 'created', 'updated', 'pinned'] as const).map((key) => {
      const way = sortOf(sort.value, key);
      return {
        label:
          key === 'pinned' && way
            ? t(way === 'desc' ? 'folder.by.pinnedLast' : 'folder.by.pinnedFirst')
            : t(`folder.by.${key}`),
        icon: way ? (way === 'desc' ? icons.descending : icons.ascending) : undefined,
        onSelect: (event: Event) => {
          event.preventDefault(); // The menu stays open for the next click, like the sort button's.
          sort.value = cycleSort(sort.value, key);
        },
      };
    });
    return [
      [
        { label: t('common.newNote'), icon: icons.noteAdd, onSelect: () => navigateTo(newNotePath(folder?.id)) },
        { label: t('common.newFolder'), icon: icons.folderAdd, onSelect: () => createFolder(folder?.id) },
      ],
      [
        {
          label: t('folder.sort'),
          icon: icons.sort,
          children: [
            sorts,
            [{ label: t('folder.reset'), icon: icons.reset, disabled: !sort.value, onSelect: () => (sort.value = '') }],
          ],
        },
        ...(folder ? [copyMenu(folder)] : []),
      ],
    ];
  }

  /** What right-clicking an item offers, the same wherever it shows. from: its folder, for ⌘Z to put it back. */
  function itemMenu(item: MenuItem, from = async () => item.parent_id ?? parentOf(item)): ContextMenuItem[][] {
    const move = {
      label: t('search.moveTo'),
      icon: icons.move,
      onSelect: async () => {
        const folder = await pickFolder(item.kind === 'folder' ? [item.id] : []);
        if (folder) await moveItem(item.id, folder === ROOT ? null : folder, await from());
      },
    };
    const remove = {
      label: t('common.delete'),
      icon: icons.delete,
      color: 'error' as const,
      onSelect: () => removeItem(item),
    };
    if (item.kind === 'note') {
      const pinned = isPinned(item.id);
      const pin = {
        label: pinned ? t('items.unpin') : t('items.pin'),
        icon: pinned ? icons.unpin : icons.pin,
        onSelect: () => pinItem(item, !pinned),
      };
      const lock = {
        label: item.readonly ? t('note.unlock') : t('note.lock'),
        icon: item.readonly ? icons.unlock : icons.lock,
        onSelect: () => lockItem(item, !item.readonly),
      };
      return [
        ...openMenu(item.id),
        [copyMenu(item)],
        has('noteLock') ? [pin, lock] : [pin],
        [
          { label: t('items.share'), icon: icons.share, onSelect: () => shareItem(item) },
          move,
          { label: t('settings.export'), icon: icons.export, onSelect: () => exportItems([item.id]) },
        ],
        [remove],
      ];
    }

    const favorite = isPinned(item.id);

    return [
      [
        { label: t('items.open'), icon: icons.folder, onSelect: () => navigateTo(`/folders/${item.id}`) },
        { label: t('common.newNote'), icon: icons.noteAdd, onSelect: () => navigateTo(newNotePath(item.id)) },
        { label: t('common.newFolder'), icon: icons.folderAdd, onSelect: () => createFolder(item.id) },
      ],
      [copyMenu(item)],
      [
        {
          label: favorite ? t('items.removeFavorite') : t('items.addFavorite'),
          icon: favorite ? icons.unfavorite : icons.favorite,
          onSelect: () => pinItem(item, !favorite),
        },
      ],
      [
        { label: t('common.rename'), icon: icons.rename, onSelect: () => renameFolder(item) },
        move,
        { label: t('settings.export'), icon: icons.export, onSelect: () => exportItems([item.id]) },
      ],
      [remove],
    ];
  }

  /** What right-clicking one of several selected items offers: the actions on all of them. done: after a move or a delete. */
  function selectionMenu(items: MenuItem[], done: () => void): ContextMenuItem[][] {
    const ids = items.map((item) => item.id);
    // Each item's folder, for ⌘Z to put it back.
    const origins = async () =>
      Object.fromEntries(
        await Promise.all(items.map(async (item) => [item.id, item.parent_id ?? (await parentOf(item))])),
      );
    return [
      [
        {
          label: t('search.moveTo'),
          icon: icons.move,
          onSelect: async () => {
            const folder = await pickFolder(items.filter((item) => item.kind === 'folder').map((item) => item.id));
            if (!folder) return;
            await moveItem(ids, folder === ROOT ? null : folder, await origins());
            done();
          },
        },
        { label: t('settings.export'), icon: icons.export, onSelect: () => exportItems(ids) },
      ],
      [
        {
          label: t('common.delete'),
          icon: icons.delete,
          color: 'error' as const,
          onSelect: async () => {
            await removeItems(items);
            done();
          },
        },
      ],
    ];
  }

  function tagMenu(value: string): ContextMenuItem[][] {
    return [
      [
        { label: t('common.rename'), icon: icons.rename, onSelect: () => renameTag(value) },
        { label: t('items.copyName'), icon: icons.copy, onSelect: () => copy(`#${value}`) },
      ],
      [{ label: t('common.delete'), icon: icons.delete, color: 'error' as const, onSelect: () => removeTag(value) }],
    ];
  }

  return { itemMenu, selectionMenu, backgroundMenu, tagMenu };
}

function isPinned(id: string) {
  return useNuxtData<Pinned[]>('pinned').data.value?.some((note) => note.id === id) ?? false;
}
