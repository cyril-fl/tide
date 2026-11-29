import assert from 'node:assert/strict';
import { test } from 'node:test';
import { binNotes, linkTargets, shadeOf, shadeSteps } from '../app/utils/graph.ts';

test('the [[ menu offers the other named notes, the closest ones first for a Pro account', () => {
  const notes = [
    { id: 'a', title: 'A', path: '/A' },
    { id: 'b', title: 'B', path: '/B' },
    { id: 'c', title: 'C', path: '/C' },
    { id: 'd', title: 'D', path: '/D' },
    { id: 'e', title: '', path: '/' },
  ];
  const neighbors = [
    { id: 'c', title: 'C', path: '/C', shared: 2 },
    { id: 'b', title: 'B', path: '/B', shared: 1 },
  ];
  const titles = (id: string | undefined, near?: typeof neighbors) =>
    linkTargets(notes, id, near).map((note) => note.title);
  assert.deepEqual(titles('a', neighbors), ['C', 'B', 'D']);
  assert.deepEqual(titles('a'), ['B', 'C', 'D']);
  assert.deepEqual(titles(undefined), ['A', 'B', 'C', 'D']);
  assert.deepEqual(
    linkTargets([], 'a', neighbors).map((note) => note.title),
    ['C', 'B'],
  );
});

test('the neighbors the API left out join the [[ menu when they hold the text typed (#150)', () => {
  const found = [{ id: 'x', title: 'Projet', path: '/Projet' }];
  const neighbors = [
    { id: 'y', title: 'Courses', path: '/Projets/Courses', shared: 1 },
    { id: 'z', title: 'Lait', path: '/Lait', shared: 3 },
  ];
  assert.deepEqual(
    linkTargets(found, undefined, neighbors, 'PROJET').map((note) => note.id),
    ['y', 'x'],
  );
});

test('the graph bins the notes into cells and shades them by count, every shade used at any zoom', () => {
  const notes = [{ x: 1, y: 1 }, { x: 2, y: 3 }, { x: 9, y: 1 }, { y: 50 }];
  const cells = binNotes(notes, 5, 5);
  assert.deepEqual(
    [...cells].map(([key, list]) => [key, list.length]),
    [
      ['0,0', 2],
      ['1,0', 1],
      ['10,10', 1],
    ],
  );

  assert.deepEqual(shadeSteps([1, 1, 1]), [1]);
  assert.equal(shadeOf([1], 1), 3); // a single shade is the darkest
  const steps = shadeSteps([1, 1, 2, 2, 3, 5, 8, 13, 40, 120]);
  assert.equal(steps.length, 4);
  assert.equal(steps.at(-1), 120);
  assert.deepEqual(
    [1, 120].map((count) => shadeOf(steps, count)),
    [0, 3],
  );
  assert.deepEqual(shadeSteps([4, 4]), [1, 2, 4]); // halved down to 1: few notes still spread over the shades
});
