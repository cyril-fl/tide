import assert from 'node:assert/strict';
import { test } from 'node:test';
import { edgeStep } from '../app/utils/edgeScroll.ts';

// A panel from 100 to 600 on screen, edges of 48 px.
test('edgeStep does not scroll out of the edges', () => {
  assert.equal(edgeStep(100, 600, 300), 0);
  assert.equal(edgeStep(100, 600, 148), 0);
  assert.equal(edgeStep(100, 600, 552), 0);
});

test('edgeStep scrolls down at the bottom edge, faster the closer, capped past it', () => {
  assert.equal(edgeStep(100, 600, 553), 1);
  assert.equal(edgeStep(100, 600, 576), 8);
  assert.equal(edgeStep(100, 600, 600), 16);
  assert.equal(edgeStep(100, 600, 800), 16);
});

test('edgeStep scrolls up at the top edge', () => {
  assert.equal(edgeStep(100, 600, 124), -8);
  assert.equal(edgeStep(100, 600, 0), -16);
});
