import type { FolderPath, Item, Pinned, Recent, Tag } from '~/types/items';

// The part of the API's message saying a folder name is taken (domain.ErrFolderExists).
const TAKEN = 'already exists here';
// The part of the API's message saying the parent folder is gone or in the trash (ErrParentNotFound).
export const NO_PARENT = 'parent folder not found';

/** What a menu needs of an item: a list's row has it all, the sidebar and the tabs less. path: from the root. */
export type MenuItem = Pick<Item, 'id' | 'kind' | 'title'> &
  Partial<Pick<Item, 'parent_id' | 'readonly'>> & { path?: string };

/** Every change to the items: the views read again what they show afterwards. */
export function useItems() {
  const api = useApi();
  const { prompt } = useDialogs();
  const { t } = useI18n();
  const { forget } = useTabs();

  // On failure the toast already told the user.
  async function act<T>(request: () => Promise<T>): Promise<T | undefined> {
    try {
      const result = await request();
      await refreshNuxtData();
      return result;
    } catch {
      return undefined;
    }
  }

  async function createFolder(parentId?: string) {
    const title = await prompt({
      title: t('common.newFolder'),
      placeholder: t('items.folderName'),
      action: t('common.save'),
    });
    if (!title) return;
    const body = { title, parent_id: parentId };
    return act(() =>
      api<Item>('/api/folders', {
        method: 'POST',
        body,
        conflict: t('items.nameTaken'),
        invalid: { [NO_PARENT]: t('items.parentInTrash') },
      }),
    );
  }

  async function renameFolder(folder: Pick<Item, 'id' | 'title'>) {
    const title = await prompt({ title: t('items.renameFolder'), value: folder.title, action: t('common.rename') });
    if (!title || title === folder.title) return;
    return act(() =>
      api<Item>(`/api/folders/${folder.id}`, { method: 'PATCH', body: { title }, conflict: t('items.nameTaken') }),
    );
  }

  function removeItem(item: Pick<Item, 'id' | 'kind'>) {
    return removeItems([item]);
  }

  /** The API removes one item per call: they go together, read again once. The notes trashed leave the tabs. */
  // TODO: the notes of a folder trashed keep their tab until opened (the 404 removes it), list them if that bites.
  function remove(items: Pick<Item, 'id' | 'kind'>[]) {
    return act(async () => {
      await Promise.all(
        items.map((item) =>
          api(`/api/${item.kind === 'folder' ? 'folders' : 'notes'}/${item.id}`, { method: 'DELETE' }),
        ),
      );
      forget(items.map((item) => item.id));
      return true;
    });
  }

  function removeItems(items: Pick<Item, 'id' | 'kind'>[]) {
    const ids = items.map((item) => item.id);
    return inTurn(async () => recordStep(await remove(items), { undo: () => restore(ids), redo: () => remove(items) }));
  }

  function move(ids: string[], parentId: string | null) {
    return act(() =>
      api<Item[]>('/api/move', {
        method: 'POST',
        body: { ids, parent_id: parentId ?? undefined },
        conflict: { [TAKEN]: t('items.nameTaken'), 'into itself': t('items.cycle') },
        invalid: { [NO_PARENT]: t('items.parentInTrash') },
      }),
    );
  }

  /** One id or several, all from the folder from, or each from its own (a tag's notes); a null parent is the root. */
  function moveItem(
    ids: string | string[],
    parentId: string | null,
    from: string | null | Record<string, string | null>,
  ) {
    const list = [ids].flat();
    const back = async () => {
      if (typeof from === 'string' || from === null) return move(list, from);
      const groups = Map.groupBy(list, (id) => from[id] ?? null);
      for (const [parent, group] of groups) if (!(await move(group, parent))) return undefined;
      return true;
    };
    return inTurn(async () => recordStep(await move(list, parentId), { undo: back, redo: () => move(list, parentId) }));
  }

  function restore(ids: string[]) {
    return act(() =>
      api<Item[]>('/api/restore', {
        method: 'POST',
        body: { ids },
        conflict: { [TAKEN]: t('items.nameTaken'), 'in the trash': t('items.parentInTrash') },
      }),
    );
  }

  function restoreItem(id: string) {
    return restore([id]);
  }

  /** Pins a note, or makes a folder a favorite. */
  function pinItem(item: Pick<Item, 'id' | 'kind'>, pinned: boolean) {
    const resource = item.kind === 'folder' ? 'folders' : 'notes';
    return act(() => api(`/api/${resource}/${item.id}`, { method: 'PATCH', body: { pinned } }));
  }

  /** Locks a note read-only, or unlocks it: an open editor follows when the views read again. */
  function lockItem(item: Pick<Item, 'id'>, readonly: boolean) {
    return act(() => api(`/api/notes/${item.id}`, { method: 'PATCH', body: { readonly } }));
  }

  function emptyTrash() {
    return act(() => api('/api/trash', { method: 'DELETE', timeout: API_SLOW }));
  }

  /** Deletes one removal for good, with what went with it. */
  function purgeItem(id: string) {
    return act(() => api(`/api/trash/${id}`, { method: 'DELETE' }));
  }

  /** Downloads the zip of these items with what they hold: the API sends it as an attachment, the page stays. */
  function exportItems(ids: string[]) {
    const query = new URLSearchParams(ids.map((id) => ['id', id]));
    window.location.assign(`${useRuntimeConfig().public.apiBase}/api/export?${query}`);
  }

  return {
    createFolder,
    renameFolder,
    removeItem,
    removeItems,
    moveItem,
    restoreItem,
    undo: undoStep,
    redo: redoStep,
    pinItem,
    lockItem,
    emptyTrash,
    purgeItem,
    exportItems,
  };
}

/** The pinned notes and favorite folders, read once for the sidebar, the menus and the editor. */
export function usePinned() {
  const api = useApi();
  return useLazyAsyncData('pinned', () => api<Pinned[]>('/api/pinned'), { default: () => [] as Pinned[] });
}

/** The notes last opened, for the sidebar and the search palette. */
export function useRecent() {
  const api = useApi();
  return useLazyAsyncData('recent', () => api<Recent[]>('/api/recent', { quiet: true }), {
    default: () => [] as Recent[],
    dedupe: 'defer',
  });
}

/** Stands for the root in a select, which refuses '' as a value; the API takes no parent for it. */
export const ROOT = 'root';

/** Where items can go, for a select: the root, then every folder but the excluded ones, by its name over its parent's path. */
export function useDestinations(exclude: () => string[] = () => []) {
  const api = useApi();
  const { t } = useI18n();
  const { icons } = useIcons();
  // defer: the views that each ask for it at once share the pending request rather than cancelling and resending it.
  // getCachedData: a view mounted after it came back takes the list too; refreshNuxtData still fetches it again.
  const { data: folders } = useLazyAsyncData('folder-paths', () => api<FolderPath[]>('/api/folders'), {
    default: () => [] as FolderPath[],
    dedupe: 'defer',
    getCachedData: (key, nuxtApp, ctx) => (ctx.cause === 'initial' ? nuxtApp.payload.data[key] : undefined),
  });
  return computed(() => [
    {
      label: t('common.root'),
      description: undefined as string | undefined,
      value: ROOT,
      path: '/',
      icon: icons.folder,
    },
    ...folders.value
      .filter((folder) => !exclude().includes(folder.id))
      .map((folder) => {
        const cut = folder.path.lastIndexOf('/');
        const parent = folder.path.slice(1, cut).replaceAll('/', ' / ');
        return {
          label: folder.path.slice(cut + 1),
          description: parent || undefined,
          path: folder.path,
          value: folder.id,
          icon: icons.folder,
        };
      }),
  ]);
}

/** The folder the page shows, where a new note or folder goes; undefined at the root and elsewhere. */
export function currentFolder(route: { path: string; params: Record<string, unknown> }) {
  return route.path.startsWith('/folders/') ? (route.params.id as string) : undefined;
}

/** The page of a tag; the API's route is the same under /api. */
export function tagPath(value: string) {
  return `/tags/${encodeURIComponent(value)}`;
}

// snippet: the index of the account's snippet the note starts with; tags: the #tags it starts with.
export function newNotePath(parentId?: string, snippet?: number, tags?: string[]) {
  return { path: '/notes/new', query: { parent: parentId, snippet, tags: tags?.join(',') || undefined } };
}

/** Items a folder holds, the root without an id; only those of this kind when given. */
export function useChildren(parentId?: string, kind?: Item['kind']) {
  const api = useApi();
  const query = { parent: parentId, kind };
  const key = `items:${parentId ?? 'root'}${kind ? `:${kind}` : ''}`;
  return useLazyAsyncData(key, () => api<Item[]>('/api/items', { query }), {
    default: () => [] as Item[],
  });
}

/** Every tag of the account, with its id:a saved search's criteria match tags by id, never by their decrypted value. */
export function useTags() {
  const api = useApi();
  return useLazyAsyncData('tags-list', () => api<Tag[]>('/api/tags'), { default: () => [] as Tag[] });
}
