import assert from 'node:assert/strict';
import { afterEach, test } from 'node:test';
import { useApi, useUpload } from '../app/composables/useApi.ts';

// The globals faked below that other test files use for real: put back after each test.
const real = { setTimeout, clearTimeout, XMLHttpRequest: globalThis.XMLHttpRequest };
const realNavigator = Object.getOwnPropertyDescriptor(globalThis, 'navigator');
afterEach(() => {
  Object.assign(globalThis, real);
  if (realNavigator) Object.defineProperty(globalThis, 'navigator', realNavigator);
});

type Answer = { status?: number; error?: string } | 'ok';

// The Nuxt auto-imports useApi reads, faked: $fetch answers as told, one answer per try, and records the calls.
function fake({ answers = [] as Answer[], path = '/notes/n1', online = true } = {}) {
  const fetched: { path: string; options: Record<string, unknown> }[] = [];
  const toasts: Record<string, unknown>[] = [];
  const navigations: unknown[] = [];
  const hooks: string[] = [];
  const slow = { value: false };
  Object.defineProperty(globalThis, 'navigator', { value: { onLine: online }, configurable: true });
  Object.assign(globalThis, {
    useToast: () => ({ add: (toast: Record<string, unknown>) => void toasts.push(toast) }),
    useI18n: () => ({ t: (key: string) => key }),
    useRoute: () => ({ path, fullPath: `${path}?x=1` }),
    useNuxtApp: () => ({ callHook: async (name: string) => void hooks.push(name) }),
    navigateTo: async (to: unknown) => void navigations.push(to),
    useRuntimeConfig: () => ({ public: { apiBase: 'http://api' } }),
    useState: () => slow,
    // The retry's wait of a second, skipped.
    setTimeout: (run: () => void) => (run(), 0),
    $fetch: async (path: string, options: Record<string, unknown>) => {
      fetched.push({ path, options });
      const answer = answers.shift() ?? 'ok';
      if (answer === 'ok') return 'ok';
      throw Object.assign(new Error('fetch'), { status: answer.status, data: { error: answer.error } });
    },
  });
  return { fetched, toasts, navigations, hooks, slow };
}

const titles = (toasts: Record<string, unknown>[]) => toasts.map((toast) => toast.title);

test('a 401 opens the login page, back here afterwards, without a toast', async () => {
  const api = fake({ answers: [{ status: 401 }] });
  await assert.rejects(useApi()('/api/me'));
  assert.deepEqual(api.hooks, ['session:changed']);
  assert.deepEqual(api.navigations, [{ path: '/login', query: { redirect: '/notes/n1?x=1' } }]);
  assert.deepEqual(api.toasts, []);
});

test('a 401 on the login page itself is a toast: the password is wrong', async () => {
  const api = fake({ answers: [{ status: 401, error: 'invalid credentials' }], path: '/login' });
  await assert.rejects(useApi()('/api/login', { method: 'POST' }));
  assert.deepEqual(api.navigations, []);
  assert.deepEqual(titles(api.toasts), ['invalid credentials']);
});

test('quiet leaves the toast to the page: always, or for its statuses', async () => {
  let api = fake({ answers: [{ status: 404 }, { status: 404 }, { status: 500, error: 'boom' }] });
  await assert.rejects(useApi()('/api/a', { quiet: true }));
  await assert.rejects(useApi()('/api/a', { quiet: [404] }));
  await assert.rejects(useApi()('/api/a', { method: 'POST', quiet: [404] }));
  assert.deepEqual(titles(api.toasts), ['boom']);
  // quiet never hides the login page.
  api = fake({ answers: [{ status: 401 }] });
  await assert.rejects(useApi()('/api/a', { quiet: true }));
  assert.equal(api.navigations.length, 1);
});

test('a 409 says the text for its part of the message, with the buttons kept until closed', async () => {
  const api = fake({
    answers: [
      { status: 409, error: 'folder already exists here' },
      { status: 409, error: 'something else' },
      { status: 409, error: 'stale' },
    ],
  });
  const post = { method: 'POST', conflict: { 'already exists': 'taken' } };
  await assert.rejects(useApi()('/api/folders', post));
  await assert.rejects(useApi()('/api/folders', post));
  const actions = [{ label: 'reload' }];
  await assert.rejects(useApi()('/api/notes/n1', { method: 'PATCH', conflict: 'changed', conflictActions: actions }));
  assert.deepEqual(api.toasts, [
    { title: 'taken', color: 'error' },
    { title: 'something else', color: 'error' },
    { title: 'changed', color: 'error', actions, duration: 0 },
  ]);
});

test('offline, no toast per call; online without an answer, the network is slow', async () => {
  let api = fake({ answers: [{}, {}], online: false });
  await assert.rejects(useApi()('/api/a'));
  assert.deepEqual(api.toasts, []);
  assert.equal(api.slow.value, false);

  api = fake({ answers: [{}] });
  await assert.rejects(useApi()('/api/a', { method: 'POST' }));
  assert.deepEqual(titles(api.toasts), ['api.down']);
  assert.equal(api.slow.value, true);
  await useApi()('/api/a');
  assert.equal(api.slow.value, false);
});

test('a GET is tried again once after no answer or a gateway error, a write never', async () => {
  let api = fake({ answers: [{ status: 502 }] });
  assert.equal(await useApi()('/api/a'), 'ok');
  assert.equal(api.fetched.length, 2);
  assert.deepEqual(api.toasts, []);

  api = fake({ answers: [{}, {}] });
  await assert.rejects(useApi()('/api/a'));
  assert.equal(api.fetched.length, 2);

  api = fake({ answers: [{ status: 500 }] });
  await assert.rejects(useApi()('/api/a'));
  assert.equal(api.fetched.length, 1);

  api = fake({ answers: [{ status: 503 }] });
  await assert.rejects(useApi()('/api/a', { method: 'DELETE' }));
  assert.equal(api.fetched.length, 1);
});

test('a call goes to the API with the session cookie and the name of this tab', async () => {
  const api = fake();
  await useApi()('/api/a', { method: 'POST', body: { x: 1 } });
  const options = api.fetched[0]!.options;
  assert.equal(options.baseURL, 'http://api');
  assert.equal(options.credentials, 'include');
  assert.equal(options.retry, false);
  assert.deepEqual(options.body, { x: 1 });
  assert.ok((options.headers as Record<string, string>)['Tide-Client']);
});

// An XMLHttpRequest that answers status (0: the network failed) once sent.
function fakeXhr(status: number, response: unknown = null) {
  const sent: string[] = [];
  class Xhr {
    status = status;
    response = response;
    upload = {};
    withCredentials = false;
    onload?: () => void;
    onerror?: () => void;
    open(method: string, url: URL) {
      sent.push(`${method} ${url}`);
    }
    setRequestHeader() {}
    abort() {}
    send() {
      queueMicrotask(() => (status ? this.onload?.() : this.onerror?.()));
    }
  }
  Object.assign(globalThis, { XMLHttpRequest: Xhr, clearTimeout: () => {} });
  return sent;
}

test('an upload fails like a call: the login page on a 401, a toast unless quiet, the down text without network', async () => {
  fake();
  const sent = fakeXhr(201, { id: 'f1' });
  assert.deepEqual(await useUpload()('/api/files', { body: 'x', query: { name: 'a.png' } }), { id: 'f1' });
  assert.deepEqual(sent, ['POST http://api/api/files?name=a.png']);

  let api = fake();
  fakeXhr(401);
  await assert.rejects(useUpload()('/api/files', { body: 'x' }), { status: 401 });
  assert.equal(api.navigations.length, 1);

  api = fake();
  fakeXhr(413, { error: 'too large' });
  await assert.rejects(useUpload()('/api/files', { body: 'x', tooLarge: 'max 10 MB' }));
  await assert.rejects(useUpload()('/api/files', { body: 'x', quiet: [413] }));
  assert.deepEqual(titles(api.toasts), ['max 10 MB']);

  api = fake();
  fakeXhr(0);
  await assert.rejects(useUpload()('/api/files', { body: 'x' }));
  await assert.rejects(useUpload()('/api/files', { body: 'x', quiet: true }));
  assert.deepEqual(titles(api.toasts), ['api.down']);
});
