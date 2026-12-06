import assert from 'node:assert/strict';
import { test } from 'node:test';
import { getSchema } from '@tiptap/core';
import { TaskItem, TaskList } from '@tiptap/extension-list';
import { MarkdownManager } from '@tiptap/markdown';
import { Node } from '@tiptap/pm/model';
import { EditorState, TextSelection } from '@tiptap/pm/state';
import StarterKit from '@tiptap/starter-kit';
import { joinListItemBackward } from '../app/utils/listBackspace.ts';

const extensions = [StarterKit, TaskList, TaskItem.configure({ nested: true })];
const schema = getSchema(extensions);
const markdown = new MarkdownManager({ extensions });

// Backspace with the cursor at the start of the text `at`, the markdown after it, or null when it does nothing.
function backspace(source: string, at: string) {
  const doc = Node.fromJSON(schema, markdown.parse(source));
  let pos = -1;
  doc.descendants((node, p) => {
    if (pos < 0 && node.isText && node.text === at) pos = p;
  });
  let state = EditorState.create({ doc, selection: TextSelection.create(doc, pos) });
  const done = joinListItemBackward(state, (tr) => (state = state.apply(tr)));
  return done ? markdown.serialize(state.doc.toJSON()).trim() : null;
}

test('joins an item to the one above, the list stays whole', () => {
  assert.equal(backspace('- un\n- deux\n- trois\n- quatre', 'trois'), '- un\n- deuxtrois\n- quatre');
});

test('joins a task to the one above', () => {
  assert.equal(backspace('- [ ] un\n- [ ] deux', 'deux'), '- [ ] undeux');
});

test('leaves the first item, and text out of lists, to the other handlers', () => {
  assert.equal(backspace('- un\n- deux', 'un'), null);
  assert.equal(backspace('- un\n  - sous\n- deux', 'sous'), null);
  assert.equal(backspace('un\n\ndeux', 'deux'), null);
});
