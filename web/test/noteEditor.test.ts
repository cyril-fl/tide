import assert from 'node:assert/strict';
import { afterEach, test } from 'node:test';
import { computed, ref } from 'vue';
import type { ItemDetail } from '../app/types/items.ts';
import { useLeaveNote } from '../app/composables/useLeaveNote.ts';
import { useNoteConflicts } from '../app/composables/useNoteConflicts.ts';
import { branchState, useNoteForks } from '../layers/history/app/composables/useNoteForks.ts';
import { mergedText } from '../app/utils/merge.ts';
import { displayTitle, retitle } from '../app/utils/title.ts';

type Call = { url: string; method?: string; body?: unknown; quiet?: unknown };
type Answer = unknown | { status: number };

const realFetch = globalThis.fetch;
afterEach(() => {
  globalThis.fetch = realFetch;
  Reflect.deleteProperty(globalThis, 'window');
  Reflect.deleteProperty(globalThis, 'document');
});

// The Nuxt auto-imports of the editor's composables, faked: the API answers by "METHOD url" (a { status } throws),
// toasts, dialogs and hooks are recorded.
function fake(answers: Record<string, Answer[]> = {}, { pro = true, neighbors = {} as object, panel = false } = {}) {
  const calls: Call[] = [];
  const toasts: { title: string; actions?: unknown[] }[] = [];
  const hooks: Record<string, () => void> = {};
  const listeners: Record<string, (event?: unknown) => unknown> = {};
  const leaves: (() => Promise<boolean>)[] = [];
  const unmounts: (() => unknown)[] = [];
  const asked = { conflicts: [] as unknown[], confirms: 0, trash: [] as unknown[], navigations: [] as unknown[] };
  const dialogs = { conflict: undefined as string | undefined, confirm: true };
  Object.assign(globalThis, {
    // useLeaveNote listens on them, through useEventListener faked below.
    window: {},
    document: {},
    computed,
    displayTitle,
    retitle,
    mergedText,
    useIcons: () => ({ icons: new Proxy({}, { get: (_, name) => name }) }),
    useI18n: () => ({ t: (key: string) => key, locale: ref('fr') }),
    usePlan: () => ({ has: () => pro }),
    useContextPanel: () => ref(panel),
    useNeighbors: () => ({ data: ref({ forks: [], original: [], ...neighbors }) }),
    useToast: () => ({ add: (toast: (typeof toasts)[0]) => void toasts.push(toast), remove: () => {} }),
    useDialogs: () => ({
      resolveConflict: async (parts: unknown) => (asked.conflicts.push(parts), dialogs.conflict),
      confirm: async () => (asked.confirms++, dialogs.confirm),
    }),
    useMergeTrash: () => async (_fork: unknown, _before: string, _after: string, chosen?: boolean) => (
      asked.trash.push(chosen),
      chosen ?? true
    ),
    useNuxtApp: () => ({ hook: (name: string, run: () => void) => ((hooks[name] = run), () => {}) }),
    useRuntimeConfig: () => ({ public: { apiBase: 'http://api' } }),
    useItems: () => ({ removeItem: async (item: unknown) => void calls.push({ url: 'removeItem', body: item }) }),
    useTabs: () => ({ leaves: new Map() }),
    useEventListener: (_target: unknown, name: string, run: () => unknown) => void (listeners[name] ??= run),
    onBeforeRouteLeave: (run: () => Promise<boolean>) => void leaves.push(run),
    onBeforeUnmount: (run: () => unknown) => void unmounts.push(run),
    navigateTo: async (to: unknown) => void asked.navigations.push(to),
    useApi:
      () =>
      async (url: string, options: { method?: string; body?: unknown; quiet?: unknown } = {}) => {
        const method = options.method ?? 'GET';
        calls.push({ url, method: options.method, body: options.body, quiet: options.quiet });
        const answer = answers[`${method} ${url}`]?.shift();
        if (answer && typeof answer === 'object' && 'status' in answer) throw answer;
        return answer;
      },
  });
  return { calls, toasts, hooks, listeners, leaves, unmounts, asked, dialogs };
}

// The editor's saver, faked: what it holds and whether it works.
function saver({ busy = false, idle = true, held = null as { content?: string } | null } = {}) {
  const log: string[] = [];
  return {
    log,
    take: () => (log.push('take'), held),
    push: (changes: object) => void log.push(`push ${JSON.stringify(changes)}`),
    flush: async () => void log.push('flush'),
    isBusy: () => busy,
    isIdle: () => idle,
  } as unknown as ReturnType<typeof import('../app/utils/saver.ts').createSaver> & { log: string[] };
}

// Lets the calls the composables start without awaiting them end.
const settle = () => new Promise((resolve) => setTimeout(resolve, 0));

const detail = (content: string, extra: object = {}) =>
  ({ content, item: { id: 'n1', updated_at: 'v2', created_at: 'v1' }, ...extra }) as unknown as ItemDetail;

function conflicts(answers: Record<string, Answer[]>, { idle = true } = {}) {
  const api = fake(answers);
  const shown: string[] = [];
  const remembered: unknown[] = [];
  const failed = ref(true);
  const note = useNoteConflicts({
    id: ref('n1'),
    readonly: ref(false),
    failed,
    saver: saver({ idle }),
    saved: () => 'a\nb\nc',
    typed: () => 'typed',
    remember: (current) => void remembered.push(current.content),
    place: () => {},
    setText: (text) => void shown.push(`set ${text}`),
    showText: (current) => void shown.push(`show ${current.content}`),
  });
  return { ...api, note, shown, remembered, failed };
}

test('a 409 merges the text typed here with the note as the API has it, changes in different places on their own', async () => {
  const run = conflicts({
    'GET /api/notes/n1': [detail('a\nb\nC')],
    'POST /api/merge': [{ parts: [{ lines: ['A', 'b', 'C'] }], conflicts: 0 }],
  });
  run.note.refused({ status: 409 }, { content: 'A\nb\nc' });
  assert.equal(run.note.stale(), true);
  await settle();
  assert.deepEqual(run.calls[1]!.body, { base: 'a\nb\nc', mine: 'A\nb\nc', theirs: 'a\nb\nC', kind: 'plain' });
  assert.deepEqual(run.shown, ['set A\nb\nC']);
  assert.deepEqual(run.remembered, ['a\nb\nC']);
  assert.deepEqual(
    run.toasts.map((toast) => toast.title),
    ['note.merged'],
  );
  assert.equal(run.note.stale(), false);
  assert.equal(run.failed.value, false);
});

test('a 409 in the same place keeps the text typed here as a version, then asks', async () => {
  const rows = [
    { kind: 'removed', line: 'X' },
    { kind: 'added', line: 'Y' },
  ];
  const run = conflicts({
    'GET /api/notes/n1': [detail('a\nX\nc')],
    'POST /api/merge': [
      { parts: [{ lines: ['a'] }, { mine: ['Y'], theirs: ['X'], rows }, { lines: ['c'] }], conflicts: 1 },
    ],
  });
  run.dialogs.conflict = 'chosen';
  run.note.refused({ status: 409 }, { content: 'a\nY\nc' });
  await settle();
  assert.deepEqual(run.calls[2], {
    url: '/api/notes/n1/versions',
    method: 'POST',
    body: { content: 'a\nY\nc' },
    quiet: true,
  });
  assert.equal(run.asked.conflicts.length, 1);
  assert.deepEqual(run.shown, ['set chosen']);
});

test('a note locked meanwhile is not merged: the toast offers to reload', async () => {
  const run = conflicts({ 'GET /api/notes/n1': [detail('a\nb\nC', { readonly: true })] });
  run.note.refused({ status: 409 }, { content: 'A\nb\nc' });
  await settle();
  assert.deepEqual(run.shown, []);
  assert.equal(run.toasts[0]!.title, 'note.changedElsewhere');
  assert.equal(run.toasts[0]!.actions!.length, 1);
  assert.equal(run.note.stale(), true);
});

test('another refusal merges nothing', async () => {
  const run = conflicts({});
  run.note.refused({ status: 500 }, { content: 'A' });
  await settle();
  assert.deepEqual(run.calls, []);
  assert.equal(run.note.stale(), false);
});

test('the views read again: the text saved here keeps up, a change elsewhere shows, or a banner while typing', async () => {
  let run = conflicts({ 'GET /api/notes/n1': [detail('a\nb\nc'), detail('other')] });
  run.hooks['app:data:refresh']!();
  await settle();
  run.hooks['app:data:refresh']!();
  await settle();
  assert.deepEqual(run.remembered, ['a\nb\nc']);
  assert.deepEqual(run.shown, ['show other']);

  run = conflicts({ 'GET /api/notes/n1': [detail('other')] }, { idle: false });
  run.hooks['app:data:refresh']!();
  await settle();
  assert.deepEqual(run.shown, []);
  assert.deepEqual(
    run.toasts.map((toast) => toast.title),
    ['note.changedLive'],
  );
});

function leaving({
  id = 'n1' as string | null,
  empty = false,
  ...held
}: Parameters<typeof saver>[0] & { id?: string | null; empty?: boolean } = {}) {
  const api = fake();
  const fetched: { url: string; init: RequestInit }[] = [];
  let ok = true;
  globalThis.fetch = (async (url: string, init: RequestInit) => (fetched.push({ url, init }), { ok })) as never;
  const s = saver(held);
  const failed = ref(false);
  useLeaveNote({
    id: ref(id ?? undefined),
    parent: ref('f1'),
    isEmpty: ref(empty),
    failed,
    saver: s,
    version: () => 'v2',
    remember: () => {},
    created: () => {},
  });
  return { ...api, fetched, saver: s, failed, refuse: () => void (ok = false) };
}

test('closing the page sends what is typed with keepalive, over the version it was written on', async () => {
  let run = leaving({ held: { content: 'text' } });
  await run.listeners.pagehide!();
  assert.equal(run.fetched[0]!.url, 'http://api/api/notes/n1');
  assert.equal(run.fetched[0]!.init.method, 'PATCH');
  assert.equal(run.fetched[0]!.init.keepalive, true);
  assert.deepEqual(JSON.parse(run.fetched[0]!.init.body as string), { content: 'text', updated_at: 'v2' });

  // A new note is created in its folder; refused, the changes wait in the queue again.
  run = leaving({ id: null, held: { content: 'text' } });
  run.refuse();
  await run.listeners.pagehide!();
  assert.equal(run.fetched[0]!.init.method, 'POST');
  assert.deepEqual(JSON.parse(run.fetched[0]!.init.body as string), { content: 'text', parent_id: 'f1' });
  assert.deepEqual(run.saver.log, ['take', 'push {"content":"text"}']);
});

test('closing the page: an emptied note goes to the trash, a note being created is not sent twice', async () => {
  let run = leaving({ empty: true, held: { content: '' } });
  await run.listeners.pagehide!();
  assert.equal(run.fetched[0]!.init.method, 'DELETE');

  run = leaving({ id: null, busy: true, held: { content: 'text' } });
  await run.listeners.pagehide!();
  assert.deepEqual(run.fetched, []);
  assert.deepEqual(run.saver.log, []);
});

test('a note too long for keepalive goes by a plain request', async () => {
  const run = leaving({ held: { content: 'x'.repeat(64 * 1024) } });
  await run.listeners.pagehide!();
  assert.deepEqual(run.fetched, []);
  assert.equal(run.saver.log.at(-1), 'flush');
});

test('leaving sends what is typed first, and asks before losing a failed save', async () => {
  let run = leaving();
  assert.equal(await run.leaves[0]!(), true);
  assert.deepEqual(run.saver.log, ['flush']);
  assert.equal(run.asked.confirms, 0);

  run = leaving();
  run.failed.value = true;
  run.dialogs.confirm = false;
  assert.equal(await run.leaves[0]!(), false);
  assert.equal(run.asked.confirms, 1);
});

test('an emptied note left goes to the trash', async () => {
  const run = leaving({ empty: true });
  for (const unmount of run.unmounts) await unmount();
  assert.deepEqual(run.calls.at(-1), { url: 'removeItem', body: { id: 'n1', kind: 'note' } });
});

function forks(answers: Record<string, Answer[]>, options: Parameters<typeof fake>[1] = {}) {
  const api = fake(answers, options);
  const shown: unknown[] = [];
  const { mergeIn, rebase } = useNoteForks({
    id: ref('n1'),
    readonly: ref(false),
    failed: ref(false),
    saver: saver(),
    showSaved: async (note) => void shown.push(note.content),
  });
  const settled = async (run: Promise<void>) => {
    await run;
    for (let i = 0; i < 5; i++) await settle();
  };
  return {
    ...api,
    shown,
    merge: (id: string) => settled(mergeIn(id)),
    rebase: () => settled(rebase()),
  };
}

const merged = { parts: [{ lines: ['a', 'B'] }], conflicts: 0 };
const mergeAnswers = () => ({
  'GET /api/notes/f2/fork': [
    { base: 'a\nb', fork_of: 'n1' },
    { base: 'a\nb', fork_of: 'n1' },
  ],
  'GET /api/notes/f2': [detail('a\nB'), detail('a\nB')],
  'GET /api/notes/n1': [detail('a\nb'), detail('a\nb')],
  'POST /api/merge': [merged, merged],
});

test('a fork merged in: the merged text is saved, the fork trashed as chosen', async () => {
  const run = forks(
    { ...mergeAnswers(), 'POST /api/notes/f2/merge': [detail('a\nB')] },
    { neighbors: { forks: [{ id: 'f2', title: 'Fork' }] } },
  );
  await run.merge('f2');
  assert.deepEqual(run.calls.find((call) => call.url === '/api/merge')!.body, {
    base: 'a\nb',
    mine: 'a\nB',
    theirs: 'a\nb',
    kind: 'fork',
  });
  const post = run.calls.find((call) => call.url === '/api/notes/f2/merge')!;
  assert.deepEqual(post.body, { content: 'a\nB', base: 'a\nB', updated_at: 'v2', trash: true });
  assert.deepEqual(run.shown, ['a\nB']);
  assert.equal(run.toasts.at(-1)!.title, 'fork.mergedTrashed');
});

test('a fork merged from elsewhere than its original opens the original, with no undo in its toast', async () => {
  const run = forks({
    'GET /api/notes/f2/fork': [{ base: 'a\nb', fork_of: 'o1' }],
    'GET /api/notes/f2': [detail('a\nB')],
    'GET /api/notes/o1': [detail('a\nb')],
    'POST /api/merge': [merged],
    'POST /api/notes/f2/merge': [detail('a\nB')],
  });
  await run.merge('f2');
  assert.deepEqual(run.shown, []);
  assert.deepEqual(run.asked.navigations, ['/notes/o1']);
  assert.equal(run.toasts.at(-1)!.actions, undefined);
});

test('a merge refused by a 409 is merged again once, with the choice already made, then the toast says why', async () => {
  const run = forks(
    { ...mergeAnswers(), 'POST /api/notes/f2/merge': [{ status: 409 }, { status: 409 }] },
    { neighbors: { forks: [{ id: 'f2', title: 'Fork' }] } },
  );
  await run.merge('f2');
  const posts = run.calls.filter((call) => call.url === '/api/notes/f2/merge');
  assert.deepEqual(
    posts.map((call) => call.quiet),
    [[409], false],
  );
  assert.deepEqual(run.asked.trash, [undefined, true]);
  assert.deepEqual(run.shown, []);
});

test('a fork rebased: the API merges the original into it, the merged text saved', async () => {
  const run = forks({
    'GET /api/notes/n1/fork': [{ base: 'a\nb', fork_of: 'o1' }],
    'GET /api/notes/n1': [detail('a\nb')],
    'GET /api/notes/o1': [detail('a\nB')],
    'POST /api/merge': [merged],
    'POST /api/notes/n1/rebase': [detail('a\nB')],
  });
  await run.rebase();
  assert.deepEqual(run.calls.find((call) => call.url === '/api/merge')!.body, {
    base: 'a\nb',
    mine: 'a\nb',
    theirs: 'a\nB',
    kind: 'rebase',
  });
  assert.deepEqual(run.shown, ['a\nB']);
});

test('a rebase whose original is gone says so and saves nothing', async () => {
  const run = forks(
    {
      'GET /api/notes/n1/fork': [{ base: 'a', fork_of: 'o1' }],
      'GET /api/notes/n1': [detail('a')],
      'GET /api/notes/o1': [{ status: 404 }],
    },
    { neighbors: { original: [{}] } },
  );
  await run.rebase();
  assert.equal(run.toasts.at(-1)!.title, 'fork.rebaseGone');
  assert.equal(
    run.calls.some((call) => call.method === 'POST'),
    false,
  );
});

test('a fork is ahead, behind or diverged from its original, nothing when in step', () => {
  assert.equal(branchState({ changed: true })?.key, 'ahead');
  assert.equal(branchState({ behind: true })?.key, 'behind');
  assert.equal(branchState({ changed: true, behind: true })?.key, 'diverged');
  assert.equal(branchState({}), undefined);
  assert.equal(branchState(undefined), undefined);
});
