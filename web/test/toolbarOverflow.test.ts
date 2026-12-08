import assert from 'node:assert/strict';
import { test } from 'node:test';
import { fitGroups } from '../app/utils/toolbarOverflow.ts';

test('every group when they all fit, or before measuring', () => {
  assert.equal(fitGroups([100, 200, 300], 300), 3);
  assert.equal(fitGroups([], 50), 0);
});

test('the groups that leave room for the ⋯ button, none on a tiny width', () => {
  assert.equal(fitGroups([100, 200, 300], 299), 2);
  assert.equal(fitGroups([100, 200, 300], 220), 1);
  assert.equal(fitGroups([100, 200, 300], 120), 0);
});

test('a smaller ⋯ button leaves room for more', () => {
  assert.equal(fitGroups([100, 200, 300], 240, 32), 2);
});
