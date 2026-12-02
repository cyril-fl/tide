import assert from 'node:assert/strict';
import { afterEach, test } from 'node:test';
import { computed, ref, toValue } from 'vue';
import { UPLOAD_STALL, UploadStopped } from '../app/composables/useApi.ts';
import { useNoteUpload } from '../app/composables/useNoteUpload.ts';
import { useSlashMenu } from '../app/composables/useSlashMenu.ts';
import { command } from '../app/utils/editorModule.ts';
import { fileSize } from '../app/utils/storage.ts';

afterEach(() => Reflect.deleteProperty(globalThis, 'window'));

// The Nuxt auto-imports of the writer's composables, faked: the upload answers as told, toasts and listeners are recorded.
function fake(answer: (options: { onProgress: (loaded: number, total: number) => void }) => unknown) {
  const toasts = {
    added: [] as { title: string; color?: string }[],
    updated: [] as unknown[],
    removed: [] as unknown[],
  };
  const listeners: Record<string, (event: KeyboardEvent) => void> = {};
  const sent: unknown[] = [];
  Object.assign(globalThis, {
    window: {},
    computed,
    ref,
    toValue,
    fileSize,
    UploadStopped,
    UPLOAD_STALL,
    useI18n: () => ({
      t: (key: string, values?: object) => (values ? `${key} ${JSON.stringify(values)}` : key),
      locale: ref('en'),
    }),
    useToast: () => ({
      add: (toast: { title: string; color?: string }) => (toasts.added.push(toast), { id: toasts.added.length }),
      update: (id: number, toast: unknown) => void toasts.updated.push([id, toast]),
      remove: (id: number) => void toasts.removed.push(id),
    }),
    useUpload: () => async (url: string, options: { onProgress: (loaded: number, total: number) => void }) => {
      sent.push([url, options]);
      return answer(options);
    },
    useEventListener: (_target: unknown, name: string, run: (event: KeyboardEvent) => void) =>
      void (listeners[name] = run),
  });
  return { toasts, listeners, sent };
}

const file = { name: 'cat.png' } as File;

test('an uploaded file is cited by its id, its progress shown in a toast removed after', async () => {
  const { toasts, sent } = fake(({ onProgress }) => (onProgress(512, 2048), { id: 'f1' }));
  assert.equal(await useNoteUpload()(file), '/api/files/f1');
  assert.equal(sent[0]?.[0 as never], '/api/files');
  assert.equal(toasts.added.length, 1);
  assert.match(toasts.added[0]!.title, /note.fileSending/);
  assert.equal(toasts.updated.length, 1);
  assert.deepEqual(toasts.removed, [1]);
});

test('a refused upload tells why by its status, and gives no file', async () => {
  for (const [status, key] of [
    [413, 'note.imageTooLarge'],
    [415, 'note.imageType'],
    [500, 'note.imageFailed'],
  ] as const) {
    const { toasts } = fake(() => Promise.reject({ status }));
    assert.equal(await useNoteUpload()(file), null);
    assert.equal(toasts.added[1]?.color, 'error');
    assert.match(toasts.added[1]!.title, new RegExp(`^${key} `));
    assert.deepEqual(toasts.removed, [1]);
  }
});

test('a stalled upload says so, a cancelled one says nothing', async () => {
  const stalled = fake(() => Promise.reject(new UploadStopped(true)));
  assert.equal(await useNoteUpload()(file), null);
  assert.match(stalled.toasts.added[1]!.title, /^note.fileStalled .*"seconds":30/);

  const cancelled = fake(() => Promise.reject(new UploadStopped(false)));
  assert.equal(await useNoteUpload()(file), null);
  assert.equal(cancelled.toasts.added.length, 1);
});

// An editor that records its commands, chained or not.
function editor() {
  const log: string[] = [];
  const chain = {
    focus: () => (log.push('focus'), chain),
    deleteRange: (range: unknown) => (log.push(`delete ${JSON.stringify(range)}`), chain),
    insertContent: (text: string) => (log.push(`insert ${text}`), chain),
    run: () => (log.push('run'), true),
  };
  return { log, editor: { chain: () => chain, commands: { focus: () => log.push('commands.focus') } } };
}

const items = [
  { kind: 'paragraph', label: 'Text' },
  { kind: 'h1', label: 'Heading 1', group: 'Headings' },
  { kind: 'h2', label: 'Heading 2', group: 'Headings' },
  { kind: 'quote', label: 'Quote' },
];
function slash(written: { log: string[]; editor: object }, menus = [{ pluginKey: 'slashMenu', items }]) {
  const ran: string[] = [];
  const handler = (kind: string) => command(() => ({ run: () => ran.push(kind) }) as never);
  const handlers = Object.fromEntries(items.map((item) => [item.kind, handler(item.kind)]));
  const menu = useSlashMenu(
    () => written.editor as never,
    () => ({ menus, handlers }) as never,
  );
  return { ...menu, ran };
}

test('the / menu puts the items of a same group in a submenu, in order', () => {
  fake(() => undefined);
  const { slashMenu } = slash(editor());
  assert.deepEqual(
    slashMenu.value.map((item) => [item.label, item.children?.map((child) => child.label)]),
    [
      ['Text', undefined],
      ['Headings', ['Heading 1', 'Heading 2']],
      ['Quote', undefined],
    ],
  );
});

test('the / menu is empty without an editor or a slash menu, and does not open then', () => {
  fake(() => undefined);
  const none = slash({ log: [], editor: undefined as never });
  assert.deepEqual(none.slashMenu.value, []);
  none.openSlash({ from: 1, to: 2 }, { left: 1, bottom: 2 } as DOMRect);
  assert.equal(none.slashOpen.value, false);
  assert.deepEqual(slash(editor(), [{ pluginKey: 'other', items }]).slashMenu.value, []);
});

test('a pick takes the / away, then runs the item', () => {
  fake(() => undefined);
  const written = editor();
  const { slashMenu, openSlash, slashAt, ran } = slash(written);
  openSlash({ from: 3, to: 4 }, { left: 10, bottom: 20 } as DOMRect);
  assert.deepEqual(slashAt.value, { range: { from: 3, to: 4 }, left: 10, top: 20 });
  slashMenu.value[1]!.children![1]!.onSelect!(new Event('select'));
  assert.deepEqual(written.log, ['focus', 'delete {"from":3,"to":4}', 'run']);
  assert.deepEqual(ran, ['h2']);
});

test('closed, the menu gives the focus back to the editor', () => {
  fake(() => undefined);
  const written = editor();
  const { openSlash, slashOpen } = slash(written);
  openSlash({ from: 3, to: 4 }, { left: 10, bottom: 20 } as DOMRect);
  assert.equal(slashOpen.value, true);
  slashOpen.value = false;
  assert.equal(slashOpen.value, false);
  assert.deepEqual(written.log, ['commands.focus']);
});

test('in the open menu, backspace takes back the /, a second / is written, other keys do nothing', () => {
  const { listeners } = fake(() => undefined);
  const written = editor();
  const { openSlash, slashOpen } = slash(written);
  const key = (name: string) => {
    let prevented = false;
    listeners.keydown!({ key: name, preventDefault: () => (prevented = true) } as KeyboardEvent);
    return prevented;
  };

  openSlash({ from: 3, to: 4 }, { left: 10, bottom: 20 } as DOMRect);
  assert.equal(key('a'), false);
  assert.deepEqual(written.log, []);
  assert.equal(key('Backspace'), true);
  assert.deepEqual(written.log, ['focus', 'delete {"from":3,"to":4}', 'run']);
  assert.equal(slashOpen.value, false);

  written.log.length = 0;
  openSlash({ from: 3, to: 4 }, { left: 10, bottom: 20 } as DOMRect);
  assert.equal(key('/'), true);
  assert.deepEqual(written.log, ['focus', 'insert /', 'run']);
  assert.equal(key('/'), false, 'closed, the menu leaves the keys alone');
});
