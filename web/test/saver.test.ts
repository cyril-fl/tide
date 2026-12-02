import assert from 'node:assert/strict';
import { test } from 'node:test';
import { createSaver, type Changes } from '../app/utils/saver.ts';

// A note that POSTs first then PATCHes, each request waiting until release() is called.
function fakeNote() {
  const calls: { method: string; changes: Changes }[] = [];
  const releases: (() => void)[] = [];
  let id: string | null = null;

  const send = async (changes: Changes) => {
    calls.push({ method: id ? 'PATCH' : 'POST', changes });
    await new Promise<void>((resolve) => releases.push(resolve));
    id = 'created';
  };
  const release = async () => {
    releases.shift()?.();
    await new Promise((resolve) => setImmediate(resolve));
  };
  return { calls, send, release };
}

test('edits during a POST give one POST then one PATCH', async () => {
  const { calls, send, release } = fakeNote();
  const saver = createSaver(send, 1000);

  saver.push({ content: 'a' });
  const done = saver.flush();

  saver.push({ content: 'ab' });
  saver.push({ content: 'abc' });
  saver.flush();

  await release();
  await release();
  await done;

  assert.deepEqual(calls, [
    { method: 'POST', changes: { content: 'a' } },
    { method: 'PATCH', changes: { content: 'abc' } },
  ]);
});

test('flush sends what waits without the delay', async () => {
  const sent: Changes[] = [];
  const saver = createSaver(async (changes) => void sent.push(changes), 60_000);

  saver.push({ content: 'a' });
  await saver.flush();

  assert.deepEqual(sent, [{ content: 'a' }]);
});

test('a failure keeps the changes, newer ones win', async () => {
  const sent: Changes[] = [];
  let fail = true;
  const saver = createSaver(async (changes) => {
    if (fail) throw new Error('down');
    sent.push(changes);
  }, 60_000);

  saver.push({ content: 'a' });
  await saver.flush();
  assert.deepEqual(sent, []);

  fail = false;
  saver.push({ content: 'ab' });
  await saver.flush();

  assert.deepEqual(sent, [{ content: 'ab' }]);
});

test('send returning false keeps the changes without retrying in a loop', async () => {
  let calls = 0;
  const saver = createSaver(async () => {
    calls++;
    return false;
  }, 60_000);

  saver.push({ content: 'a' });
  await saver.flush();

  assert.equal(calls, 1);
  assert.deepEqual(saver.take(), { content: 'a' });
});

test('take empties the queue', async () => {
  let calls = 0;
  const saver = createSaver(async () => void calls++, 60_000);

  saver.push({ content: 'a' });
  assert.deepEqual(saver.take(), { content: 'a' });
  await saver.flush();

  assert.equal(calls, 0);
});

// The editor flushes on `online` and on the page visible again (#259): both may fire together.
test('a failed send goes once when the network comes back, without a new edit', async () => {
  const sent: Changes[] = [];
  let fail = true;
  const saver = createSaver(async (changes) => {
    if (fail) throw new Error('down');
    sent.push(changes);
  }, 60_000);

  saver.push({ content: 'a' });
  await saver.flush();
  assert.deepEqual(sent, []);

  fail = false;
  await Promise.all([saver.flush(), saver.flush()]);
  await saver.flush();

  assert.deepEqual(sent, [{ content: 'a' }]);
});

// The editor takes a text changed on the API only when nothing typed waits to go.
test('idle only once nothing waits nor goes', async () => {
  const saver = createSaver(async () => {}, 60_000);
  assert.equal(saver.isIdle(), true);

  saver.push({ content: 'a' });
  assert.equal(saver.isIdle(), false);
  const sending = saver.flush();
  assert.equal(saver.isIdle(), false);
  await sending;

  assert.equal(saver.isIdle(), true);
});

// #265: what is not sent yet is heard, to be kept beyond a reload; null once all went.
test('unsent hears the changes waiting or going, then null once sent', async () => {
  const heard: (Changes | null)[] = [];
  let fail = true;
  const saver = createSaver(
    async () => {
      if (fail) throw new Error('down');
    },
    60_000,
    (changes) => heard.push(changes),
  );

  saver.push({ content: 'a' });
  await saver.flush();
  assert.deepEqual(heard, [{ content: 'a' }]); // A failure keeps the copy as it was.

  saver.take(); // Left as heard: the page closing may not send it.
  assert.deepEqual(heard, [{ content: 'a' }]);

  fail = false;
  saver.push({ content: 'ab' });
  await saver.flush();
  assert.deepEqual(heard, [{ content: 'a' }, { content: 'ab' }, null]);
});

test('an edit during a send is heard with the changes going', async () => {
  const heard: (Changes | null)[] = [];
  let release = () => {};
  const saver = createSaver(
    () => new Promise<undefined>((resolve) => (release = () => resolve(undefined))),
    60_000,
    (changes) => heard.push(changes),
  );

  saver.push({ restore: true, content: 'a' });
  const sending = saver.flush();
  saver.push({ content: 'ab' });
  assert.deepEqual(heard.at(-1), { restore: true, content: 'ab' });

  release();
  await new Promise((resolve) => setImmediate(resolve));
  assert.deepEqual(heard.at(-1), { content: 'ab' }); // The first went, the second waits.
  release();
  await sending;
  assert.equal(heard.at(-1), null);
});
