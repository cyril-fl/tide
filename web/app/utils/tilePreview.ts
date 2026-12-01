import { generateHTML, type JSONContent } from '@tiptap/core';
import { TaskItem, TaskList } from '@tiptap/extension-list';
import { TableKit } from '@tiptap/extension-table';
import { MarkdownManager } from '@tiptap/markdown';
import StarterKit from '@tiptap/starter-kit';
import { WikiLink } from './wikiLink';

// What a tile draws of a note, Apple Notes style: titles, lists, tasks, tables, marks and [[links]]; images, code and rules left out.
const extensions = [
  StarterKit.configure({ link: { openOnClick: false } }),
  TaskList,
  TaskItem.configure({ nested: true }),
  TableKit.configure({ table: { resizable: false } }),
  WikiLink,
];
const markdown = new MarkdownManager({ extensions });
const BLOCKS = new Set(['paragraph', 'heading', 'bulletList', 'orderedList', 'taskList', 'blockquote', 'table']);

/** The start of a note as a document of the blocks a tile shows, empty ones dropped. */
export function tileDoc(source: string): JSONContent {
  const doc = markdown.parse(source);
  return {
    ...doc,
    content: (doc.content ?? []).filter((block) => BLOCKS.has(block.type ?? '') && block.content?.length),
  };
}

/** The tile's HTML: built by ProseMirror from the document, its text escaped. */
export function tileHTML(source: string) {
  return generateHTML(tileDoc(source), extensions);
}
