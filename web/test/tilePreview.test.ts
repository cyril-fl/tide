import assert from 'node:assert/strict';
import { test } from 'node:test';
import { tileDoc } from '../app/utils/tilePreview.ts';

const types = (source: string) => tileDoc(source).content?.map((block) => block.type);

test('a tile keeps the blocks of the editor and its images, drops comments', () => {
  assert.deepEqual(types('## Étapes\n\n- un\n- deux\n\n- [ ] tâche\n\n**gras** et [[Note]]'), [
    'heading',
    'bulletList',
    'taskList',
    'paragraph',
  ]);
  assert.deepEqual(
    types(
      '![img](/api/files/x)\n\n```go\nx\n```\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n---\n\n$$\nx^2\n$$\n\n%%\ncaché\n%%\n\nfin',
    ),
    ['image', 'codeBlock', 'table', 'horizontalRule', 'codeBlock', 'paragraph'],
  );
});

test('a [[link]] stays a link node, an embed its own', () => {
  const inline = tileDoc('voir [[Recette]] ![[Autre]]').content?.[0]?.content ?? [];
  assert.ok(inline.some((node) => node.type === 'wikiLink' && node.attrs?.target === 'Recette'));
  assert.ok(inline.some((node) => node.type === 'noteEmbed' && node.attrs?.target === 'Autre'));
});

test('a comment inside a line is a node, its text never shown', () => {
  const inline = tileDoc('texte %%secret%% fin').content?.[0]?.content ?? [];
  assert.ok(inline.some((node) => node.type === 'inlineComment'));
  assert.ok(!inline.some((node) => node.text?.includes('secret')));
});

test('a callout keeps its type, folded it keeps its title alone', () => {
  const [callout] = tileDoc('> [!tip] Astuce\n> contenu').content ?? [];
  assert.equal(callout?.attrs?.callout, 'tip');
  const [details] = tileDoc('> [!details]- Titre\n> caché').content ?? [];
  assert.equal(details?.content?.length, 1);
  assert.equal(details?.content?.[0]?.content?.[0]?.text, 'Titre');
  const [bare] = tileDoc('> [!warning]-\n> caché').content ?? [];
  assert.deepEqual(bare?.content, []);
});
