import assert from 'node:assert/strict';
import { test } from 'node:test';
import { mock } from 'bun:test';
import { getSchema } from '@tiptap/core';
import { Node } from '@tiptap/pm/model';
import { EditorState, type Plugin } from '@tiptap/pm/state';
import type { DecorationSet } from '@tiptap/pm/view';
import StarterKit from '@tiptap/starter-kit';
import { computed, nextTick, ref, watch } from 'vue';
import type { NoteRef } from '../app/types/items.ts';
import { command } from '../app/utils/editorModule.ts';
import { isCardLink, isMailLink, linkCard, linkContent, toHref } from '../app/utils/linkCard.ts';
import { headingsOf, linkTargets, WikiLink } from '../app/utils/wikiLink.ts';

// The component of a card, a .vue file bun cannot read.
mock.module('~/components/note/LinkCard.vue', () => ({ default: {} }));
const { useWebLinks } = await import('../app/composables/useWebLinks.ts');
const { usePendingLinks } = await import('../app/composables/usePendingLinks.ts');
const { useWikiLinkMenu } = await import('../app/composables/useWikiLinkMenu.ts');

const note = (id: string, title: string, path = `/${title}`) => ({ id, title, path }) as NoteRef;

// The Nuxt auto-imports the link composables read, faked: the API answers from notes (searched by title or path) and
// details, the async data runs at once and again when what it watches changes.
function fake({ notes = [] as NoteRef[], details = {} as Record<string, string> } = {}) {
  const calls: string[] = [];
  Object.assign(globalThis, {
    ref,
    computed,
    watch,
    command,
    linkTargets,
    headingsOf,
    linkCard,
    linkContent,
    toHref,
    isCardLink,
    isMailLink,
    refDebounced: (source: unknown) => source,
    useIcons: () => ({ icons: new Proxy({}, { get: (_, name) => name }) }),
    useI18n: () => ({ t: (key: string) => key }),
    useDialogs: () => ({}),
    usePlan: () => ({ has: () => false }),
    useNeighbors: () => ({ data: ref() }),
    useApi:
      () =>
      async (url: string, { query }: { query?: { q: string } } = {}) => {
        calls.push(query ? `${url}?q=${query.q}` : url);
        if (url === '/api/notes') {
          const q = query!.q.toLowerCase();
          return notes.filter((n) => `${n.title}\n${n.path}`.toLowerCase().includes(q));
        }
        return { content: details[url.split('/').pop()!] ?? '' };
      },
    useLazyAsyncData: (_key: string, fetch: () => Promise<unknown>, { watch: sources }: { watch: unknown[] }) => {
      const data = ref();
      watch(sources as never, async () => (data.value = await fetch()), { immediate: true });
      return { data };
    },
  });
  return calls;
}

// Lets the watchers run and the faked API answer.
async function settle() {
  for (let i = 0; i < 5; i++) await nextTick();
}

test('a typed link keeps the web and mail schemes, an address without one, and nothing else', () => {
  fake();
  const { isAllowedUri } = useWebLinks().module.starterKit.link;
  const valid = { defaultValidate: () => true };
  for (const url of ['https://a.b', 'HTTP://a.b', 'mailto:a@b.c', 'a.b/c', 'a@b.c'])
    assert.equal(isAllowedUri(url, valid), true, url);
  for (const url of ['javascript:alert(1)', 'tel:0600', 'file:///etc', 'data:text/html,x'])
    assert.equal(isAllowedUri(url, valid), false, url);
  assert.equal(isAllowedUri('https://a.b', { defaultValidate: () => false }), false);
});

const schema = getSchema([StarterKit, WikiLink]);
const paragraph = (...links: { target: string; id?: string }[]) =>
  Node.fromJSON(schema, {
    type: 'doc',
    content: [{ type: 'paragraph', content: links.map((attrs) => ({ type: 'wikiLink', attrs })) }],
  });

test('a waiting link has for candidates the other notes of its title whatever the case, or of its path', async () => {
  const calls = fake({
    notes: [
      note('self', 'Courses'),
      note('a', 'courses', '/A/courses'),
      note('b', 'Courses', '/B/Courses'),
      note('c', 'Pain'),
    ],
  });
  const pending = usePendingLinks(ref('self'));
  const plugin = (pending.AmbiguousLinks.config.addProseMirrorPlugins as () => Plugin[]).call({})[0]!;
  // Headings left out, resolved links and repeated targets read once.
  const doc = paragraph(
    { target: 'Courses#Lait' },
    { target: 'courses' },
    { target: '/B/Courses' },
    { target: 'Pain', id: 'c' },
  );
  const state = EditorState.create({ schema, doc, plugins: [plugin] });
  plugin.spec.view!({ state, dispatch: () => {} } as never);
  await settle();
  assert.deepEqual(calls.sort(), ['/api/notes?q=/B/Courses', '/api/notes?q=Courses', '/api/notes?q=courses']);
  assert.deepEqual(
    pending.candidates('Courses').map((n) => n.id),
    ['a', 'b'],
  );
  assert.deepEqual(
    pending.candidates('/B/Courses').map((n) => n.id),
    ['b'],
  );
  assert.deepEqual(pending.candidates('Pain'), []);

  // Several notes answer Courses and courses: those links are marked, the one by path is not.
  const marked: number[] = [];
  (plugin.props.decorations!.call(plugin, state) as DecorationSet).find().forEach((d) => marked.push(d.from));
  assert.deepEqual(marked, [1, 2]);
});

// The menu as typed after [[ in a note whose headings are given.
function type(menu: ReturnType<typeof useWikiLinkMenu>, text: string, own: string[] = []) {
  const doc = Node.fromJSON(schema, {
    type: 'doc',
    content: [
      ...own.map((heading) => ({ type: 'heading', attrs: { level: 2 }, content: [{ type: 'text', text: heading }] })),
      { type: 'paragraph', content: [{ type: 'text', text: `[[${text}` }] },
    ],
  });
  const end = doc.content.size - 1;
  return menu.suggestion.allow({
    state: EditorState.create({ schema, doc }),
    range: { from: end - text.length - 2, to: end },
  });
}

test('[[ offers the other notes found, [[Note# the headings of that note holding what follows', async () => {
  fake({
    notes: [note('self', 'Moi'), note('a', 'Courses'), note('b', 'Courses bio')],
    details: { a: '# Courses\n\n## Lait\n\n## Pain au lait\n\n## Fromage' },
  });
  const menu = useWikiLinkMenu(ref('self'));
  assert.equal(type(menu, 'cours'), true);
  await settle();
  assert.deepEqual(
    menu.items.value.map((item) => item.label),
    ['Courses', 'Courses bio'],
  );
  type(menu, 'Courses#lait');
  await settle();
  assert.deepEqual(
    menu.items.value.map((item) => [item.label, item.id, 'heading' in item && item.heading]),
    [
      ['Courses#Lait', 'a', 'Lait'],
      ['Courses#Pain au lait', 'a', 'Pain au lait'],
    ],
  );
  // A note no item names has no headings to offer.
  type(menu, 'Inconnue#');
  await settle();
  assert.deepEqual(menu.items.value, []);
});

test('[[# offers the headings of the note itself, a ] closes the menu', async () => {
  fake();
  const menu = useWikiLinkMenu(ref('self'));
  type(menu, '#ma', ['Marché', 'Liste', 'Maison']);
  await settle();
  assert.deepEqual(
    menu.items.value.map((item) => [item.label, item.id]),
    [
      ['#Marché', null],
      ['#Maison', null],
    ],
  );
  assert.equal(type(menu, 'Courses]'), false);
});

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
