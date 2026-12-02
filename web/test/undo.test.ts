import assert from 'node:assert/strict';
import { test } from 'node:test';
import { inTurn, recordStep, redoStep, undoStep } from '../app/utils/undo.ts';

// A step that logs what runs, and answers undefined (a failure) when told.
function step(name: string, log: string[], fails = { undo: false, redo: false }) {
  return {
    undo: async () => (log.push(`undo ${name}`), fails.undo ? undefined : true),
    redo: async () => (log.push(`redo ${name}`), fails.redo ? undefined : true),
  };
}

test('a failed change records no step, a step that worked hands its result back', async () => {
  const log: string[] = [];
  assert.equal(recordStep(undefined, step('failed', log)), undefined);
  assert.equal(recordStep('moved', step('a', log)), 'moved');
  await undoStep();
  assert.deepEqual(log, ['undo a']);
});

test('undo takes back the last steps first, redo does them again in order', async () => {
  const log: string[] = [];
  recordStep(true, step('a', log));
  recordStep(true, step('b', log));
  await undoStep();
  await undoStep();
  await redoStep();
  await redoStep();
  await undoStep();
  assert.deepEqual(log, ['undo b', 'undo a', 'redo a', 'redo b', 'undo b']);
  await undoStep(); // leaves nothing of a for the next tests
});

test('a new change forgets what was undone', async () => {
  const log: string[] = [];
  recordStep(true, step('a', log));
  await undoStep();
  recordStep(true, step('b', log));
  await redoStep();
  assert.deepEqual(log, ['undo a']);
  await undoStep();
});

test('a step whose undo fails is dropped: redo has nothing, the next undo takes the one before', async () => {
  const log: string[] = [];
  recordStep(true, step('a', log));
  recordStep(true, step('b', log, { undo: true, redo: false }));
  await undoStep();
  await redoStep();
  await undoStep();
  assert.deepEqual(log, ['undo b', 'undo a']);
});

test('an undo pressed before the change records its step waits for it', async () => {
  const log: string[] = [];
  let finish!: () => void;
  const answer = new Promise<void>((resolve) => (finish = resolve));
  const change = inTurn(async () => {
    await answer;
    return recordStep(true, step('slow', log));
  });
  const undone = undoStep();
  finish();
  await Promise.all([change, undone]);
  assert.deepEqual(log, ['undo slow']);
});

test('a change that throws does not block the next ones', async () => {
  await assert.rejects(
    inTurn(async () => {
      throw new Error('refused');
    }),
  );
  assert.equal(await inTurn(async () => 'next'), 'next');
});
