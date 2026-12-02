import assert from 'node:assert/strict';
import { test } from 'node:test';
import {
  binNotes,
  cellNear,
  countTags,
  linkTargets,
  placeTagLabels,
  shadeLegend,
  shadeOf,
  shadeSteps,
} from '../app/utils/graph.ts';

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

test('the pointer reaches the nearest square holding notes, the current one held against a near tie', () => {
  const grid = { step: 14, cell: 12, reach: 20, stick: 4 };
  const full = new Set(['0,0', '2,0']);
  const near = (x: number, y: number, current: string | null = null) =>
    cellNear(x, y, grid, (key) => full.has(key), current);
  assert.equal(near(6, 6), '0,0'); // on it
  assert.equal(near(-15, 6), '0,0'); // beside it, within reach
  assert.equal(near(-25, 6), null); // out of reach
  assert.equal(near(6, 40), null);
  assert.equal(near(16, 6), '0,0'); // the empty cell between: the nearer edge wins
  assert.equal(near(24, 6), '2,0');
  assert.equal(near(19, 6, '0,0'), '0,0'); // 7 px against 9: held
  assert.equal(near(26, 6, '0,0'), '2,0'); // 14 px against 2: let go
  assert.equal(near(22, 6, '0,0'), '0,0'); // 10 px against 6: held
  assert.equal(near(22, 6, '5,5'), '2,0'); // a current square without notes is not held
});

test('the graph counts the notes carrying each tag, and its legend tells what each shade stands for', () => {
  assert.deepEqual(
    [...countTags([{ tags: ['a', 'b'] }, { tags: ['a'] }, {}])],
    [
      ['a', 2],
      ['b', 1],
    ],
  );
  const shades = [0.25, 0.5, 0.75, 1];
  assert.deepEqual(
    shadeLegend(shades, [1, 3, 9, 40]).map(({ range }) => range?.text),
    ['1', '2–3', '4–9', '10–40'],
  );
  // Fewer steps than shades: the lighter shades stand for nothing, the darkest for the most notes.
  assert.deepEqual(shadeLegend(shades, [2, 5]), [
    { amount: 0.25, range: undefined },
    { amount: 0.5, range: undefined },
    { amount: 0.75, range: { text: '1–2', high: 2 } },
    { amount: 1, range: { text: '3–5', high: 5 } },
  ]);
});

test('the graph labels the most carried tags on screen, one per region when spread', () => {
  const counts = new Map([
    ['few', 1],
    ['most', 5],
    ['near', 3],
    ['far', 2],
    ['lost', 4],
    ['edge', 4],
    ['right', 4],
  ]);
  const places: Record<string, { x: number; y: number }> = {
    most: { x: 100, y: 100 },
    near: { x: 150, y: 110 }, // in the region of "most"
    far: { x: 300, y: 100 },
    few: { x: 100, y: 200 },
    edge: { x: 10, y: 100 }, // too close to the left edge
    right: { x: 390, y: 200 }, // and to the right one
  };
  const box = { width: 400, height: 300 };
  const labels = (spread: boolean, max = 18) =>
    placeTagLabels(counts, (tag) => places[tag], box, { spread, max }).map(({ tag }) => tag);
  assert.deepEqual(labels(true), ['most', 'far', 'few']);
  assert.deepEqual(labels(false), ['most', 'near', 'far', 'few']);
  assert.deepEqual(labels(false, 2), ['most', 'near']);
  assert.deepEqual(
    placeTagLabels(new Map([['most', 1]]), (tag) => places[tag], box, { spread: true, max: 1 }),
    [{ tag: 'most', x: 100, y: 100 }],
  );
});
