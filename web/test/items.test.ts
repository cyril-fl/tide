import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { Item } from '../app/types/items.ts';
import { tagPath, useItems } from '../app/composables/useItems.ts';
import { useItemCopy } from '../app/composables/useItemCopy.ts';
import { useItemMenus } from '../app/composables/useItemMenus.ts';
import { useTagChanges } from '../app/composables/useTagChanges.ts';
import { displayTitle } from '../app/utils/title.ts';
import * as undo from '../app/utils/undo.ts';

type Call = { url: string; method?: string; body?: unknown };

// The Nuxt auto-imports useItems reads, faked: an API that records its calls, dialogs that answer as told.
function fake({
  path = '/',
  pinned = [] as string[],
  answer = undefined as unknown,
  fails = false,
  split = false,
  lock = true,
} = {}) {
  const calls: Call[] = [];
  const prompts: unknown[] = [];
  const navigations: unknown[] = [];
  const forgotten: string[][] = [];
  let refreshes = 0;
  Object.assign(globalThis, {
    API_SLOW: 60_000,
    displayTitle,
    ...undo,
    tagPath,
    useTagChanges,
    useItemCopy,
    useForkNote: () => async () => {},
    useItems,
    useApi:
      () =>
      async (url: string, options: { method?: string; body?: unknown } = {}) => {
        calls.push({ url, method: options.method, body: options.body });
        if (fails) throw new Error('refused');
        return 'ok';
      },
    useRoute: () => ({ path }),
    useDialogs: () => ({
      prompt: async (props: unknown) => (prompts.push(props), answer),
      confirm: async () => answer,
    }),
    usePlan: () => ({ has: (feature: string) => feature !== 'noteLock' || lock }),
    useIcons: () => ({ icons: new Proxy({}, { get: (_, name) => name }) }),
    useI18n: () => ({ t: (key: string) => key }),
    useToast: () => ({ add: () => {} }),
    useEditMe: () => async () => {},
    useNuxtData: () => ({ data: { value: pinned.map((id) => ({ id })) } }),
    refreshNuxtData: async () => void refreshes++,
    // note:changed reads the views again, like the plugin noteChanged.
    useNuxtApp: () => ({ callHook: async (name: string) => void (name === 'note:changed' && refreshes++) }),
    navigateTo: async (to: unknown) => void navigations.push(to),
    useTabs: () => ({ forget: (ids: string[]) => void forgotten.push(ids) }),
    useSplit: () => ({ openMenu: (id: string) => (split ? [[{ label: `beside ${id}` }]] : []) }),
  });
  return { calls, navigations, prompts, forgotten, refreshes: () => refreshes };
}

const note = { id: 'n1', kind: 'note', title: 'Note' } as Item;
const folder = { id: 'f1', kind: 'folder', title: 'Folder' } as Item;

test('removing deletes each item at its route, closes their tabs, then reads again once', async () => {
  const api = fake();
  await useItems().removeItems([note, folder]);
  assert.deepEqual(api.calls, [
    { url: '/api/notes/n1', method: 'DELETE', body: undefined },
    { url: '/api/folders/f1', method: 'DELETE', body: undefined },
  ]);
  assert.deepEqual(api.forgotten, [['n1', 'f1']]);
  assert.equal(api.refreshes(), 1);
});

test('a failed request reads nothing again', async () => {
  const api = fake({ fails: true });
  assert.equal(await useItems().removeItem(note), undefined);
  assert.deepEqual(api.forgotten, []);
  assert.equal(api.refreshes(), 0);
});

test('moving takes one id or several, the root without a parent', async () => {
  const api = fake();
  await useItems().moveItem('n1', 'f1');
  await useItems().moveItem(['n1', 'n2'], null);
  assert.deepEqual(
    api.calls.map((call) => call.body),
    [
      { ids: ['n1'], parent_id: 'f1' },
      { ids: ['n1', 'n2'], parent_id: undefined },
    ],
  );
});

test('undoing a move sends the items back to their folder, or each to its own, then redo moves them again', async () => {
  const api = fake();
  const items = useItems();
  await items.moveItem('n1', 'f1', 'f0');
  await undo.undoStep();
  await undo.redoStep();
  await items.moveItem(['n1', 'n2', 'n3'], null, { n1: 'a', n2: 'b', n3: 'a' });
  await undo.undoStep();
  assert.deepEqual(
    api.calls.map((call) => [call.url, call.body]),
    [
      ['/api/move', { ids: ['n1'], parent_id: 'f1' }],
      ['/api/move', { ids: ['n1'], parent_id: 'f0' }],
      ['/api/move', { ids: ['n1'], parent_id: 'f1' }],
      ['/api/move', { ids: ['n1', 'n2', 'n3'], parent_id: undefined }],
      ['/api/move', { ids: ['n1', 'n3'], parent_id: 'a' }],
      ['/api/move', { ids: ['n2'], parent_id: 'b' }],
    ],
  );
});

test('undoing a removal restores the items, redo deletes them again', async () => {
  const api = fake();
  await useItems().removeItems([note, folder]);
  await undo.undoStep();
  await undo.redoStep();
  assert.deepEqual(
    api.calls.map((call) => `${call.method} ${call.url}`),
    [
      'DELETE /api/notes/n1',
      'DELETE /api/folders/f1',
      'POST /api/restore',
      'DELETE /api/notes/n1',
      'DELETE /api/folders/f1',
    ],
  );
  assert.deepEqual(api.calls[2]!.body, { ids: ['n1', 'f1'] });
  await undo.undoStep(); // leaves no step for the next tests
});

test('the trash restores, purges one removal or empties', async () => {
  const api = fake();
  const items = useItems();
  await items.restoreItem('n1');
  await items.purgeItem('r1');
  await items.emptyTrash();
  assert.deepEqual(api.calls, [
    { url: '/api/restore', method: 'POST', body: { ids: ['n1'] } },
    { url: '/api/trash/r1', method: 'DELETE', body: undefined },
    { url: '/api/trash', method: 'DELETE', body: undefined },
  ]);
  assert.equal(api.refreshes(), 3);
});

test('renaming a tag on its page goes to the new one', async () => {
  const api = fake({ path: '/tags/old%20tag', answer: 'new tag' });
  await useTagChanges().renameTag('old tag');
  assert.deepEqual(api.calls, [{ url: '/api/tags/old%20tag', method: 'PATCH', body: { value: 'new tag' } }]);
  assert.deepEqual(api.navigations, ['/tags/new%20tag']);
  assert.equal(api.refreshes(), 1);
});

test('renaming a tag elsewhere stays there, and an unchanged name sends nothing', async () => {
  const api = fake({ answer: 'new' });
  await useTagChanges().renameTag('old');
  assert.deepEqual(api.navigations, []);
  await useTagChanges().renameTag('new');
  assert.equal(api.calls.length, 1);
});

test('a tag is deleted only once confirmed, its page left for the home', async () => {
  const refused = fake({ answer: false });
  await useTagChanges().removeTag('a');
  assert.deepEqual(refused.calls, []);

  const api = fake({ path: '/tags/a', answer: true });
  await useTagChanges().removeTag('a');
  assert.deepEqual(api.calls, [{ url: '/api/tags/a', method: 'DELETE', body: undefined }]);
  assert.deepEqual(api.navigations, ['/']);
});

test('a failed tag change stays on the page and reads nothing again', async () => {
  const api = fake({ path: '/tags/a', answer: 'b', fails: true });
  await useTagChanges().renameTag('a');
  assert.deepEqual(api.navigations, []);
  assert.equal(api.refreshes(), 0);
});

const labels = (menu: { label?: string }[][]) => menu.map((group) => group.map((entry) => entry.label));

test('a note offers to pin or unpin it, lock or unlock it, to move, share and export it, then to delete it', () => {
  const share = [['items.share', 'fork.create', 'search.moveTo', 'settings.export'], ['common.delete']];
  fake();
  assert.deepEqual(labels(useItemMenus().itemMenu(note)), [['items.copy'], ['items.pin', 'note.lock'], ...share]);
  fake({ pinned: ['n1'] });
  assert.deepEqual(labels(useItemMenus().itemMenu({ ...note, readonly: true })), [
    ['items.copy'],
    ['items.unpin', 'note.unlock'],
    ...share,
  ]);
  fake({ split: true });
  assert.deepEqual(labels(useItemMenus().itemMenu(note)), [
    ['beside n1'],
    ['items.copy'],
    ['items.pin', 'note.lock'],
    ...share,
  ]);
  fake({ lock: false });
  assert.deepEqual(labels(useItemMenus().itemMenu(note)), [['items.copy'], ['items.pin'], ...share]);
});

test('locking from the menu patches the note, then reads again', async () => {
  const api = fake();
  const menu = useItemMenus().itemMenu({ ...note, readonly: true }) as {
    label?: string;
    onSelect?: () => Promise<void>;
  }[][];
  await menu[1]!.find((entry) => entry.label === 'note.unlock')!.onSelect!();
  assert.deepEqual(api.calls, [{ url: '/api/notes/n1', method: 'PATCH', body: { readonly: false } }]);
  assert.equal(api.refreshes(), 1);
});

test('a folder offers what goes in it, favorite, rename, move, export, then delete', () => {
  fake({ pinned: ['f1'] });
  assert.deepEqual(labels(useItemMenus().itemMenu(folder)), [
    ['items.open', 'common.newNote', 'common.newFolder'],
    ['items.copy'],
    ['items.removeFavorite'],
    ['common.rename', 'search.moveTo', 'settings.export'],
    ['common.delete'],
  ]);
});

test('pinning from the menu patches the item at its route', async () => {
  const api = fake();
  const [[pin]] = useItemMenus().itemMenu(folder).slice(2);
  await pin!.onSelect!(new Event('select'));
  assert.deepEqual(api.calls, [{ url: '/api/folders/f1', method: 'PATCH', body: { pinned: true } }]);
});
