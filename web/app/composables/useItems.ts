import type { ContextMenuItem } from '@nuxt/ui';
import type { FolderPath, Item, ItemDetail, Pinned, SavedSearch, Tag } from '~/types/items';

// The part of the API's message saying a folder name is taken (domain.ErrFolderExists).
const TAKEN = 'already exists here';
// The part of the API's message saying the parent folder is gone or in the trash (ErrParentNotFound).
export const NO_PARENT = 'parent folder not found';

/** A change that can be undone, then done again: each returns undefined when it fails. */
type Step = { undo: () => Promise<unknown>; redo: () => Promise<unknown> };
// The moves and deletions of this tab, for ⌘Z and ⌘Y: a new one forgets what was undone.
const done: Step[] = [];
let undone: Step[] = [];
// They run one after the other: a ⌘Z pressed once the list changed, but before its step is recorded, waits for it.
let queue: Promise<unknown> = Promise.resolve();
function inTurn<T>(change: () => Promise<T>): Promise<T> {
  const next = queue.then(change);
  queue = next.catch(() => {});
  return next;
}

/** What a menu needs of an item: a list's row has it all, the sidebar and the tabs less. path: from the root. */
export type MenuItem = Pick<Item, 'id' | 'kind' | 'title'> &
  Partial<Pick<Item, 'parent_id' | 'readonly'>> & { path?: string };

/** Every change to the items: the views read again what they show afterwards. */
export function useItems() {
  const api = useApi();
  const route = useRoute();
  const nuxtApp = useNuxtApp();
  const { prompt, confirm, pickFolder } = useDialogs();
  const { icons } = useIcons();
  const { t } = useI18n();
  const toast = useToast();
  const { forget } = useTabs();
  const { openMenu } = useSplit();
  const { has } = usePro();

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

  function record<T>(result: T, step: Step) {
    if (result === undefined) return result;
    done.push(step);
    done.splice(0, done.length - 50);
    undone = [];
    return result;
  }

  /** Takes back the last move or deletion; a failed one is dropped, the toast told why. */
  function undo() {
    return inTurn(async () => {
      const step = done.pop();
      if (step && (await step.undo()) !== undefined) undone.push(step);
    });
  }

  function redo() {
    return inTurn(async () => {
      const step = undone.pop();
      if (step && (await step.redo()) !== undefined) done.push(step);
    });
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
    return inTurn(async () => record(await remove(items), { undo: () => restore(ids), redo: () => remove(items) }));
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
    return inTurn(async () => record(await move(list, parentId), { undo: back, redo: () => move(list, parentId) }));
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

  async function renameTag(value: string) {
    const next = await prompt({ title: t('items.renameTag'), value, action: t('common.rename') });
    if (!next || next === value) return;
    await changeTag(value, { method: 'PATCH', body: { value: next }, conflict: t('items.tagTaken') }, tagPath(next));
  }

  /** Asks first: the tag is also erased from the text of its notes, and no trash keeps it. */
  async function removeTag(value: string) {
    const confirmed = await confirm({
      title: t('items.deleteTag', { value }),
      description: t('items.deleteTagDescription'),
      action: t('common.delete'),
    });
    if (confirmed) await changeTag(value, { method: 'DELETE' }, '/');
  }

  /** On the tag's page, leaves it for next before reading again: the old page would only find the tag gone. */
  async function changeTag(value: string, options: Parameters<typeof api>[1], next: string) {
    try {
      await api(`/api${tagPath(value)}`, options);
    } catch {
      return; // The toast already told the user.
    }
    if (route.path === tagPath(value)) await navigateTo(next, { replace: true });
    await nuxtApp.callHook('note:changed'); // The text of its notes changed: the preview reads it again too.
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

  /** Hands the note's markdown to the system's share sheet, or to the clipboard where there is none. */
  async function shareItem(item: Pick<Item, 'id' | 'title'>) {
    const note = await api<ItemDetail>(`/api/notes/${item.id}`).catch(() => undefined);
    if (!note) return; // The toast already told the user.
    const title = displayTitle(item.title, t('untitled'));
    const text = note.content ?? '';
    if (navigator.share) {
      // Cancelling the sheet rejects: nothing to say.
      await navigator.share({ title, text }).catch(() => undefined);
      return;
    }
    try {
      await navigator.clipboard.writeText(text);
      toast.add({ title: t('items.copied'), color: 'success' });
    } catch {
      // No clipboard either: the page is not a secure context (plain http).
      toast.add({ title: t('items.shareFailed'), color: 'error' });
    }
  }

  /** Copies text, or what the promise gives: a ClipboardItem keeps the click's permission while it waits (Safari). */
  async function copy(text: string | Promise<string>) {
    try {
      if (typeof text === 'string') await navigator.clipboard.writeText(text);
      else {
        const blob = text.then((value) => new Blob([value], { type: 'text/plain' }));
        await navigator.clipboard.write([new ClipboardItem({ 'text/plain': blob })]);
      }
      toast.add({ title: t('items.copiedText'), color: 'success' });
    } catch {
      // Not a secure context (plain http), or the path could not be read.
      toast.add({ title: t('items.copyFailed'), color: 'error' });
    }
  }

  /** The folder the item is in, null at the root, read from the API: the sidebar and the tabs do not know it. */
  async function parentOf(item: Pick<Item, 'id' | 'kind'>) {
    const read = await api<ItemDetail>(`/api/${item.kind}s/${item.id}`);
    return read.item.parent_id ?? null;
  }

  /** The item's path from the root, /Folder/Note, the way the MCP and the CLI name it. */
  async function pathOf(item: MenuItem) {
    if (item.path) return item.path;
    const folders = useNuxtData<FolderPath[]>('folder-paths').data.value ?? (await api<FolderPath[]>('/api/folders'));
    const at = (id: string | null) => (id ? (folders.find((folder) => folder.id === id)?.path ?? '') : '');
    if (item.kind === 'folder') return at(item.id);
    return `${at(item.parent_id ?? (await parentOf(item)))}/${item.title}`;
  }

  /** The Copy submenu, to hand an item to an agent or another note. */
  function copyMenu(item: MenuItem): ContextMenuItem {
    const title = displayTitle(item.title, t('untitled'));
    const note = item.kind === 'note';
    return {
      label: t('items.copy'),
      icon: icons.copy,
      children: [
        { label: t('items.copyLink'), onSelect: () => copy(`${location.origin}/${item.kind}s/${item.id}`) },
        { label: t('items.copyId'), onSelect: () => copy(item.id) },
        { label: t('items.copyPath'), onSelect: () => copy(pathOf(item)) },
        { label: t(note ? 'items.copyTitle' : 'items.copyName'), onSelect: () => copy(title) },
        ...(note ? [{ label: t('items.copyWikiLink'), onSelect: () => copy(`[[${title}]]`) }] : []),
      ],
    };
  }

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

  return {
    createFolder,
    renameFolder,
    removeItem,
    removeItems,
    moveItem,
    restoreItem,
    undo,
    redo,
    pinItem,
    emptyTrash,
    purgeItem,
    exportItems,
    shareItem,
    itemMenu,
    copyMenu,
    backgroundMenu,
    renameTag,
    removeTag,
    tagMenu,
  };
}

/** The pinned notes and favorite folders, read once for the sidebar, the menus and the editor. */
export function usePinned() {
  const api = useApi();
  return useLazyAsyncData('pinned', () => api<Pinned[]>('/api/pinned'), { default: () => [] as Pinned[] });
}

function isPinned(id: string) {
  return useNuxtData<Pinned[]>('pinned').data.value?.some((note) => note.id === id) ?? false;
}

/** Stands for the root in a select, which refuses '' as a value; the API takes no parent for it. */
export const ROOT = 'root';

/** Where items can go, for a select: the root, then every folder by its path but the excluded ones. */
export function useDestinations(exclude: () => string[] = () => []) {
  const api = useApi();
  const { t } = useI18n();
  // defer: the views that each ask for it at once share the pending request rather than cancelling and resending it.
  // getCachedData: a view mounted after it came back takes the list too; refreshNuxtData still fetches it again.
  const { data: folders } = useLazyAsyncData('folder-paths', () => api<FolderPath[]>('/api/folders'), {
    default: () => [] as FolderPath[],
    dedupe: 'defer',
    getCachedData: (key, nuxtApp, ctx) => (ctx.cause === 'initial' ? nuxtApp.payload.data[key] : undefined),
  });
  return computed(() => [
    { label: t('common.root'), value: ROOT },
    ...folders.value
      .filter((folder) => !exclude().includes(folder.id))
      .map((folder) => ({ label: folder.path, value: folder.id })),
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

// Items read at once: about 40 KB, where a folder of 48,000 notes was 9 MB in one answer.
const PAGE = 200;

/**
 * A long list read by pages, the API counting them all in X-Total-Count: a hole stands for an item not read yet,
 * load fills them. fetch reads one page, handing the query and onResponse to the API.
 */
export function usePages<T>(
  key: MaybeRefOrGetter<string>,
  fetch: (
    query: { limit: number; offset: number },
    onResponse: (context: { response: Response }) => void,
  ) => Promise<T[]>,
) {
  const loading = new Set<string>();

  async function read(page: number) {
    let total = 0;
    const items = await fetch(
      { limit: PAGE, offset: page * PAGE },
      ({ response }) => void (total = Number(response.headers.get('X-Total-Count'))),
    );
    return { page, items, total };
  }

  function place(all: (T | undefined)[], { page, items, total }: Awaited<ReturnType<typeof read>>) {
    all.length = total;
    all.splice(page * PAGE, items.length, ...items);
  }

  // Read again after every change: the first page and those read since, the total as it is now.
  const { data, status, error } = useLazyAsyncData(
    key,
    async () => {
      const pages = [0];
      for (let page = 1; page * PAGE < data.value.length; page++) if (data.value[page * PAGE]) pages.push(page);
      const all: (T | undefined)[] = [];
      for (const result of await Promise.all(pages.map(read))) place(all, result);
      return all;
    },
    { default: () => [] as (T | undefined)[] },
  );

  /** Reads the pages holding the items from one index to another, both included, that are not read yet. */
  async function load(from: number, to: number) {
    const current = toValue(key);
    for (let page = Math.floor(from / PAGE); page <= Math.floor(to / PAGE); page++) {
      if (data.value[page * PAGE] || loading.has(`${current}:${page}`)) continue;
      loading.add(`${current}:${page}`);
      try {
        const result = await read(page);
        if (toValue(key) !== current) return; // Another list in the meantime, as a new search.
        const all = [...data.value];
        place(all, result);
        data.value = all;
      } catch {
        // The toast already told the user; scrolling there again tries again.
      } finally {
        loading.delete(`${current}:${page}`);
      }
    }
  }

  return { items: data, status, error, load };
}

/** Items a folder holds by pages, the root without an id, in the order of useSort; kind keeps folders or notes only. */
export function useFolderPages(parentId?: string, kind?: MaybeRefOrGetter<Item['kind'] | undefined>) {
  const api = useApi();
  const sort = useSort();
  return usePages(
    () => `items:${parentId ?? 'root'}:${sort.value}:${toValue(kind) ?? ''}:pages`,
    (query, onResponse) =>
      api<Item[]>('/api/items', {
        query: { parent: parentId, sort: sort.value, kind: toValue(kind), ...query },
        onResponse,
      }),
  );
}

/** Every tag of the account, with its id:a saved search's criteria match tags by id, never by their decrypted value. */
export function useTags() {
  const api = useApi();
  return useLazyAsyncData('tags-list', () => api<Tag[]>('/api/tags'), { default: () => [] as Tag[] });
}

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
