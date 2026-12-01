import assert from 'node:assert/strict';
import { test } from 'node:test';
import { tileDoc } from '../app/utils/tilePreview.ts';

const types = (source: string) => tileDoc(source).content?.map((block) => block.type);

test('a tile keeps the text blocks and tables, drops images, code and rules', () => {
  assert.deepEqual(types('## Étapes\n\n- un\n- deux\n\n- [ ] tâche\n\n**gras** et [[Note]]'), [
    'heading',
    'bulletList',
    'taskList',
    'paragraph',
  ]);
  assert.deepEqual(types('![img](/api/files/x)\n\n```go\nx\n```\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n---\n\nfin'), [
    'table',
    'paragraph',
  ]);
});

test('a [[link]] stays a link node', () => {
  const inline = tileDoc('voir [[Recette]]').content?.[0]?.content ?? [];
  assert.ok(inline.some((node) => node.type === 'wikiLink' && node.attrs?.target === 'Recette'));
});
