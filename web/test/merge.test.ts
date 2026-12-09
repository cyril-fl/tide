import assert from 'node:assert/strict';
import { test } from 'node:test';
import { choose, mergedText, pickedLines } from '../app/utils/merge';
import type { MergePart } from '../app/utils/merge';
import type { MergeRow } from '../app/types/items';

// The merges themselves are the API's (core/services/textmerge): here, what the app does with their parts.
const rows: MergeRow[] = [
  { kind: 'same', line: 'a' },
  { kind: 'removed', line: 'b' },
  { kind: 'added', line: 'B' },
  { kind: 'same', line: 'c' },
  { kind: 'removed', line: 'd' },
];

test('a conflict resolved line by line keeps the lines picked on each side, in order', () => {
  assert.deepEqual(pickedLines(rows, [true, false, true, true, true]), ['a', 'B', 'c', 'd']);
  assert.deepEqual(pickedLines(rows, choose(rows, 'mine')), ['a', 'B', 'c']);
  assert.deepEqual(pickedLines(rows, choose(rows, 'theirs')), ['a', 'b', 'c', 'd']);
  assert.deepEqual(pickedLines(rows, choose(rows, 'both')), ['a', 'B', '', 'b', 'c', 'd']);
});

test('a side emptied in a conflict adds no blank line', () => {
  const emptied: MergeRow[] = [{ kind: 'removed', line: 'x' }];
  assert.deepEqual(pickedLines(emptied, choose(emptied, 'mine')), []);
});

test('the merged text joins the parts, each conflict picked or with both sides by default', () => {
  const parts: MergePart[] = [
    { lines: ['# Courses', ''] },
    {
      mine: ['- Lait demi-écrémé'],
      theirs: ["- Lait d'avoine"],
      rows: [
        { kind: 'removed', line: "- Lait d'avoine" },
        { kind: 'added', line: '- Lait demi-écrémé' },
      ],
    },
    { lines: ['- Œufs'] },
  ];
  assert.equal(mergedText(parts), "# Courses\n\n- Lait demi-écrémé\n\n- Lait d'avoine\n- Œufs");
  assert.equal(mergedText(parts, [['- Lait']]), '# Courses\n\n- Lait\n- Œufs');
});
