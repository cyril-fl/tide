import { Extension } from '@tiptap/core';
import { joinTextblockBackward } from '@tiptap/pm/commands';
import type { Command } from '@tiptap/pm/state';

/**
 * Backspace at the start of a list item that has one above joins its text to that item, as Apple Notes does: lifted
 * out (Tiptap's way), the item cut the list in two around a paragraph. The first item of a list keeps Tiptap's way.
 */
export const joinListItemBackward: Command = (state, dispatch) => {
  const { $from, empty } = state.selection;
  const depth = $from.depth - 1;
  if (!empty || $from.parentOffset > 0 || depth < 1) return false;
  const item = $from.node(depth);
  const isItem = item.type.name === 'listItem' || item.type.name === 'taskItem';
  if (!isItem || $from.index(depth) > 0 || $from.index(depth - 1) === 0) return false;
  return joinTextblockBackward(state, dispatch);
};

export const ListBackspace = Extension.create({
  name: 'listBackspace',
  // Before the list keymap, which lifts the item.
  priority: 1000,
  addKeyboardShortcuts() {
    return { Backspace: ({ editor }) => joinListItemBackward(editor.state, editor.view.dispatch) };
  },
});
