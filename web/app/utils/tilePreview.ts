import { generateHTML, mergeAttributes, type JSONContent } from '@tiptap/core';
import Image from '@tiptap/extension-image';
import { TaskItem, TaskList } from '@tiptap/extension-list';
import { TableKit } from '@tiptap/extension-table';
import { MarkdownManager } from '@tiptap/markdown';
import StarterKit from '@tiptap/starter-kit';
import { Callout } from './callout';
import { BlockComment, InlineComment } from './comment';
import { BlockMath, InlineMath } from './math';
import { noteEmbed } from './noteEmbed';
import { WikiLink } from './wikiLink';

// What a tile draws of a note, Apple Notes style: the blocks of the editor, comments hidden, a ```mermaid as its code
// (drawn by the editor alone), a folded callout as its title, an embed as its link, an image shrunk by the API.
const shared = [
  StarterKit.configure({ link: { openOnClick: false }, blockquote: false }),
  TaskList,
  TaskItem.configure({ nested: true }),
  TableKit.configure({ table: { resizable: false } }),
  InlineMath,
  BlockMath,
  InlineComment,
  BlockComment,
  noteEmbed(),
  WikiLink,
];
const markdown = new MarkdownManager({ extensions: [...shared, Image, Callout] });
const BLOCKS = new Set([
  'paragraph',
  'heading',
  'bulletList',
  'orderedList',
  'taskList',
  'blockquote',
  'table',
  'codeBlock',
]);
// Blocks without content of their own.
const EMPTY = new Set(['horizontalRule', 'image']);

/** An image of the account at the width of a tile (?w=256, the original when no wider), loaded when its tile shows. */
function tileImage(baseURL: string) {
  return Image.extend({
    renderHTML({ HTMLAttributes }) {
      const src: string = HTMLAttributes.src ?? '';
      return [
        'img',
        mergeAttributes(HTMLAttributes, {
          src: src.startsWith('/api/files/') ? `${baseURL}${src}?w=256` : src,
          loading: 'lazy',
        }),
      ];
    },
  });
}

/** A callout folded when the note opens (> [!note]-) keeps its title, or its label alone when it has none, as the editor shows it. */
function folded(block: JSONContent): JSONContent {
  if (block.type !== 'blockquote' || block.attrs?.fold !== '-') return block;
  const titled = block.attrs.titled || block.attrs.callout?.toLowerCase() === 'details';
  return { ...block, content: titled ? block.content?.slice(0, 1) : [] };
}

/** The start of a note as a document of the blocks a tile shows, empty ones dropped. */
export function tileDoc(source: string): JSONContent {
  const doc = markdown.parse(source);
  return {
    ...doc,
    content: (doc.content ?? [])
      .filter((block) => EMPTY.has(block.type ?? '') || (BLOCKS.has(block.type ?? '') && block.content?.length))
      .map(folded),
  };
}

/**
 * The tile's HTML: built by ProseMirror from the document, its text escaped; the callouts named in the account's
 * language, the formulas drawn by KaTeX (loaded with the first one), the images from the API at baseURL.
 */
export async function tileHTML(source: string, labels: Record<string, string>, baseURL: string) {
  const html = generateHTML(tileDoc(source), [...shared, tileImage(baseURL), Callout.configure({ labels })]);
  if (!/data-math|language-math/.test(html)) return html;
  const [{ default: katex }] = await Promise.all([import('katex'), import('katex/dist/katex.min.css')]);
  const box = document.createElement('div');
  box.innerHTML = html;
  for (const span of box.querySelectorAll<HTMLElement>('span[data-math]'))
    span.innerHTML = katex.renderToString(span.dataset.latex ?? '', { throwOnError: false });
  for (const code of box.querySelectorAll('pre > code.language-math'))
    code.parentElement!.outerHTML = `<div>${katex.renderToString(code.textContent ?? '', { displayMode: true, throwOnError: false })}</div>`;
  return box.innerHTML;
}
