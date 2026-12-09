import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { ItemDetail } from '../app/types/items.ts';
import { useMergeTrash } from '../layers/history/app/composables/useMergeTrash.ts';
import { displayTitle } from '../app/utils/title.ts';

// The Nuxt auto-imports useMergeTrash reads, faked: the account's after_merge, a merge dialog that answers as told.
function fake(afterMerge: string | undefined, choice?: { trash: boolean; remember: boolean }) {
  const asked: unknown[] = [];
  const patched: unknown[] = [];
  Object.assign(globalThis, {
    displayTitle,
    useI18n: () => ({ t: (key: string) => key }),
    useApi: () => async () => [{ kind: 'added', lines: ['after'] }],
    usePatchMe: () => async (body: unknown) => void patched.push(body),
    useDialogs: () => ({ confirmMerge: async (props: unknown) => (asked.push(props), choice) }),
    useNuxtData: () => ({ data: { value: afterMerge ? { after_merge: afterMerge } : undefined } }),
  });
  return { trashFork: useMergeTrash(), asked, patched };
}

const fork = { item: { title: 'Fork' } } as ItemDetail;

test('the account chose for good: no dialog', async () => {
  for (const [setting, trash] of [
    ['delete', true],
    ['keep', false],
  ] as const) {
    const { trashFork, asked } = fake(setting);
    assert.equal(await trashFork(fork, 'before', 'after'), trash);
    assert.deepEqual(asked, []);
  }
});

test('a merge again after a 409 keeps the choice made', async () => {
  const { trashFork, asked } = fake('ask');
  assert.equal(await trashFork(fork, 'before', 'after', true), true);
  assert.equal(await trashFork(fork, 'before', 'after', false), false);
  assert.deepEqual(asked, []);
});

test('ask, or no setting, shows what the text becomes and takes the answer', async () => {
  const { trashFork, asked, patched } = fake(undefined, { trash: true, remember: false });
  assert.equal(await trashFork(fork, 'before', 'after'), true);
  assert.deepEqual(asked, [{ fork: 'Fork', changes: [{ kind: 'added', lines: ['after'] }], trash: false }]);
  assert.deepEqual(patched, []);
});

test('a remembered answer becomes the setting', async () => {
  const { trashFork, patched } = fake('ask', { trash: false, remember: true });
  assert.equal(await trashFork(fork, 'before', 'after'), false);
  assert.deepEqual(patched, [{ after_merge: 'keep' }]);
});

test('the dialog cancelled: nothing merged', async () => {
  const { trashFork, patched } = fake('ask', undefined);
  assert.equal(await trashFork(fork, 'before', 'after'), undefined);
  assert.deepEqual(patched, []);
});
