import assert from 'node:assert/strict';
import { test } from 'node:test';
import { mergeSidebar, moveSection, panelPlace } from '../app/utils/sidebar.ts';

test('the saved sections keep their order, the missing ones are shown at their default place, the unknown ones dropped', () => {
  assert.deepEqual(
    mergeSidebar([
      { id: 'folders', shown: false },
      { id: 'graph', shown: true },
      { id: 'recent', shown: true },
    ]).map((s) => `${s.id}:${s.shown}`),
    ['open:true', 'favorites:true', 'pinned:true', 'folders:false', 'recent:true', 'savedSearches:true', 'tags:true'],
  );
});

test('a moved section lands right before its target', () => {
  const sections = mergeSidebar([]);
  assert.deepEqual(
    moveSection(sections, 'folders', 'favorites').map((s) => s.id),
    ['open', 'folders', 'favorites', 'pinned', 'recent', 'savedSearches', 'tags'],
  );
  assert.deepEqual(moveSection(sections, 'x', 'favorites'), sections);
});

test('a panel is named by its place, up to three side by side or two stacked', () => {
  assert.equal(panelPlace(0, 1, false), undefined);
  assert.deepEqual(
    [0, 1].map((i) => panelPlace(i, 2, false)),
    ['left', 'right'],
  );
  assert.deepEqual(
    [0, 1, 2].map((i) => panelPlace(i, 3, false)),
    ['left', 'middle', 'right'],
  );
  assert.deepEqual(
    [0, 1].map((i) => panelPlace(i, 2, true)),
    ['top', 'bottom'],
  );
  assert.equal(panelPlace(1, 4, false), undefined);
});
