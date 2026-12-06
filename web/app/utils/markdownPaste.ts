import { Extension } from '@tiptap/core';
import { Plugin } from '@tiptap/pm/state';

/**
 * Whether a paste is markdown to read: lines of plain text (a .md file, a terminal), or a copy from VS Code, which adds
 * its own html. Not a rich copy (a web page, the editor itself), a file, nor a single line (links and words keep their
 * own paste handlers), nor text pasted into a code block.
 */
export function isMarkdownPaste(types: readonly string[], text: string, inCode: boolean) {
  if (inCode || types.includes('Files') || !text.includes('\n')) return false;
  return !types.includes('text/html') || types.includes('vscode-editor-data');
}

/** A markdown paste is read as markdown: ProseMirror made one paragraph of each line, so tables and lists broke. */
export const MarkdownPaste = Extension.create({
  name: 'markdownPaste',
  addProseMirrorPlugins() {
    const { editor } = this;
    return [
      new Plugin({
        props: {
          handlePaste(view, event) {
            const data = event.clipboardData;
            const text = data?.getData('text/plain') ?? '';
            if (!data || !isMarkdownPaste([...data.types], text, !!view.state.selection.$from.parent.type.spec.code))
              return false;
            editor.chain().focus().insertContent(text, { contentType: 'markdown' }).run();
            return true;
          },
        },
      }),
    ];
  },
});
