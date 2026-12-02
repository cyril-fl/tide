import assert from 'node:assert/strict';
import { test } from 'node:test';
import { getSchema, getText, getTextSerializersFromSchema } from '@tiptap/core';
import { MarkdownManager } from '@tiptap/markdown';
import { Node } from '@tiptap/pm/model';
import StarterKit from '@tiptap/starter-kit';
import { linkCard } from '../app/utils/linkCard.ts';
import { noteEmbed } from '../app/utils/noteEmbed.ts';
import { WikiLink } from '../app/utils/wikiLink.ts';

const ID = '3f2a0000-0000-0000-0000-00000000abcd';
// The editor's order: the atoms after the [[link]], their priority puts their tokenizers first.
const extensions = [StarterKit, WikiLink, noteEmbed(), linkCard({})];
const markdown = new MarkdownManager({ extensions });
const roundTrip = (source: string) => markdown.serialize(markdown.parse(source)).trim();
const inline = (source: string) => markdown.parse(source).content![0]!.content!;

test('embeds, cards, a mail link and a [[link]] read as their nodes and write back the same', () => {
  const source = `![[Courses]] ![Lait](note:${ID}) [Nuxt](https://nuxt.com "mini") [Doc](https://ui.nuxt.com/a "large") [Moi](mailto:a@b.c) [[Pain]]`;
  assert.deepEqual(
    inline(source)
      .filter((node) => node.type !== 'text')
      .map((node) => [node.type, node.attrs]),
    [
      ['noteEmbed', { target: 'Courses', id: null, heading: null }],
      ['noteEmbed', { target: 'Lait', id: ID, heading: null }],
      ['linkCard', { href: 'https://nuxt.com', text: 'Nuxt', size: 'mini' }],
      ['linkCard', { href: 'https://ui.nuxt.com/a', text: 'Doc', size: 'large' }],
      ['wikiLink', { target: 'Pain', id: null, heading: null }],
    ],
  );
  // A mail link without a size stays a hyperlink.
  assert.equal(inline(source).find((node) => node.text === 'Moi')?.marks?.[0]?.type, 'link');
  assert.equal(roundTrip(source), source);
});

test('an embed of a section and a mail card keep their parts', () => {
  for (const source of [`![Lait](note:${ID}#Marque)`, '![[Courses#Lait]]', '[Moi](mailto:a@b.c "large")']) {
    assert.equal(roundTrip(source), source);
  }
});

test('copied, an atom is its markdown', () => {
  const schema = getSchema(extensions);
  const doc = Node.fromJSON(schema, {
    type: 'doc',
    content: [
      {
        type: 'paragraph',
        content: [
          { type: 'noteEmbed', attrs: { target: 'Lait', id: ID, heading: 'Marque' } },
          { type: 'text', text: ' ' },
          { type: 'linkCard', attrs: { href: 'https://nuxt.com', text: 'Nuxt', size: 'large' } },
          { type: 'text', text: ' ' },
          // Attributes left out take their defaults.
          { type: 'linkCard', attrs: { href: 'https://a.b' } },
        ],
      },
    ],
  });
  assert.equal(
    getText(doc, { textSerializers: getTextSerializersFromSchema(schema) }),
    `![Lait](note:${ID}#Marque) [Nuxt](https://nuxt.com "large") [](https://a.b "mini")`,
  );
});
