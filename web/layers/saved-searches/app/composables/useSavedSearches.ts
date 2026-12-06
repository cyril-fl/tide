import type { ContextMenuItem } from '@nuxt/ui';
import type { SavedSearch } from '~/types/items';

/** Saved searches ("smart folders"): create/edit/delete/reorder all replace the whole list via PATCH /api/me,
 * exactly like the snippets of the settings page. */
export function useSavedSearches() {
  const { t } = useI18n();
  const { icons } = useIcons();
  const { savedSearch, confirm } = useDialogs();
  const editMe = useEditMe();

  // change makes the new list from the account's: on a 409 it runs again on the fresh one.
  function save(change: (searches: SavedSearch[]) => SavedSearch[]) {
    return editMe((me) => ({ saved_searches: change(me.saved_searches ?? []) }));
  }

  /** value: what to start from, a tag filter's criteria or the group it goes in; the dialog's switch makes it a group. */
  async function addSavedSearch(value?: Partial<SavedSearch>) {
    const added = await savedSearch({ title: t('search.saved.add'), value: value as SavedSearch });
    if (!added) return;
    const id = crypto.randomUUID();
    await save((searches) => [...searches, { ...added, id }]);
  }

  const addSavedGroup = () => addSavedSearch({ group: true });

  async function editSavedSearch(search: SavedSearch) {
    const changed = await savedSearch({
      title: t(search.group ? 'search.saved.editGroup' : 'search.saved.edit'),
      value: search,
    });
    if (!changed) return;
    await save((searches) => searches.map((s) => (s.id === search.id ? { ...changed, id: search.id } : s)));
  }

  async function removeSavedSearch(search: SavedSearch) {
    const confirmed = await confirm({
      title: t('search.saved.delete', { name: search.name }),
      action: t('common.delete'),
    });
    // What a deleted group held goes up to its own parent.
    if (confirmed) {
      await save((searches) =>
        searches
          .filter((s) => s.id !== search.id)
          .map((s) => (s.parent_id === search.id ? { ...s, parent_id: search.parent_id } : s)),
      );
    }
  }

  /** Drops what useDragItem carried onto this saved search, moving the dragged one right before it, in its group, or inside it when the target is a group. */
  async function reorderSavedSearch(draggedId: string, targetId: string) {
    if (draggedId === targetId) return;
    await save((current) => reorderSearches(current, draggedId, targetId));
  }

  function savedSearchMenu(search: SavedSearch): ContextMenuItem[][] {
    return [
      // A group fills from its own menu: the dialog has no field to pick where a new one goes.
      ...(search.group
        ? [
            [
              {
                label: t('search.saved.addInside'),
                icon: icons.savedSearch,
                onSelect: () => addSavedSearch({ parent_id: search.id }),
              },
            ],
          ]
        : []),
      [
        { label: t('common.edit'), icon: icons.rename, onSelect: () => editSavedSearch(search) },
        ...(search.group
          ? []
          : [
              {
                label: t('settings.export'),
                icon: icons.export,
                onSelect: () =>
                  window.location.assign(
                    `${useRuntimeConfig().public.apiBase}/api/export?${new URLSearchParams({ search: search.id })}`,
                  ),
              },
            ]),
      ],
      [
        {
          label: t('common.delete'),
          icon: icons.delete,
          color: 'error' as const,
          onSelect: () => removeSavedSearch(search),
        },
      ],
    ];
  }

  return { addSavedSearch, addSavedGroup, editSavedSearch, removeSavedSearch, reorderSavedSearch, savedSearchMenu };
}
