import Image from '@tiptap/extension-image';
import { NodeSelection, Plugin } from '@tiptap/pm/state';
import type { Editor, NodeViewRenderer } from '@tiptap/core';
import { mergeAttributes, type JSONContent } from '@tiptap/vue-3';

const FILES = '/api/files/';

export type ImageSize = 'small' | 'medium' | 'large';

/** The size of an image is the title of its markdown, like the cards of links: ![alt](src "small"). Left out, the image keeps its own width. */
export function imageSize(title?: string | null): ImageSize | null {
  const size = title?.toLowerCase();
  return size === 'small' || size === 'medium' || size === 'large' ? size : null;
}

/** What the markdown cites, /api/files/<id>, is on the API: in development it runs on another port. */
export function imageSrc(src: string, baseURL: string) {
  return src.startsWith(FILES) ? baseURL + src : src;
}

/** An image copied from a note comes back with the API's address: the markdown keeps /api/files/<id>. */
export function citedSrc(src: string, baseURL: string) {
  return src.startsWith(baseURL + FILES) ? src.slice(baseURL.length) : src;
}

/** An attachment of a note, a PDF or a recording: a link to /api/files/<id>, which the API sends as a download. */
export function isFileLink(href?: string | null) {
  return !!href?.startsWith(FILES);
}

/** In a new tab: the download leaves the note open, and an error of the API stays in that tab instead of replacing it. */
export function openFile(href: string, baseURL: string) {
  window.open(imageSrc(href, baseURL), '_blank', 'noopener');
}

/**
 * Sends the files to the API with upload and writes each in the note, an image or a link to the file. One after the
 * other, in order: a drop puts the first where it fell, the others after it.
 */
export async function insertFiles(
  editor: Editor,
  upload: (file: File) => Promise<string | null>,
  files: File[],
  pos?: number,
) {
  for (const file of files) {
    const src = await upload(file);
    // Left the note while it was sending: there is nothing left to write in.
    if (editor.isDestroyed) return;
    if (!src) continue;
    // A selected image (on a phone, the one just inserted) is kept: the file goes after it, not in its place.
    const { selection } = editor.state;
    if (pos === undefined && selection instanceof NodeSelection) pos = selection.to;
    const content = file.type.startsWith('image/')
      ? { type: 'image', attrs: { src, alt: file.name } }
      : { type: 'text', text: file.name, marks: [{ type: 'link', attrs: { href: src } }] };
    if (pos === undefined) editor.chain().focus().insertContent(content).run();
    else editor.chain().focus().insertContentAt(pos, content).run();
    pos = undefined;
  }
}

/**
 * The files of a note: pasted or dropped, they go to the API with upload; a click opens an image or a file in a new tab.
 */
function filesPlugin(editor: Editor, baseURL: string, upload: (file: File) => Promise<string | null>) {
  const insert = (files: File[], pos?: number) => insertFiles(editor, upload, files, pos);

  return new Plugin({
    props: {
      handlePaste(_view, event) {
        const files = [...(event.clipboardData?.files ?? [])];
        if (!files.length) return false;
        insert(files);
        return true;
      },
      handleDrop(view, event) {
        const files = [...(event.dataTransfer?.files ?? [])];
        if (!files.length) return false;
        event.preventDefault();
        insert(files, view.posAtCoords({ left: event.clientX, top: event.clientY })?.pos);
        return true;
      },
      handleClick(_view, _pos, event) {
        // ProseMirror calls it on any button: a right click, or a Ctrl+click on a Mac, opens the size menu instead.
        if (event.button !== 0 || event.ctrlKey) return false;
        // A click opens the image, its size menu is on a right click.
        const img = (event.target as HTMLElement).closest('img:not(.link-card-icon)')?.getAttribute('src');
        if (img) {
          window.open(img, '_blank', 'noopener');
          return true;
        }
        const href = (event.target as HTMLElement).closest('a')?.getAttribute('href');
        if (!isFileLink(href)) return false;
        openFile(href!, baseURL);
        return true;
      },
    },
  });
}

/** A PDF cited as an image: Safari draws its first page, other browsers fail to, and get the link to the file instead. */
function imageView(baseURL: string, options: Record<string, unknown>): NodeViewRenderer {
  return ({ node, HTMLAttributes }) => {
    const dom = document.createElement('span');
    dom.className = 'note-image';
    let shown: HTMLElement = document.createElement('img');
    const src = node.attrs.src as string | null;
    shown.addEventListener('error', () => {
      if (!isFileLink(src)) return;
      const link = document.createElement('a');
      link.href = src!;
      link.textContent = node.attrs.alt || src!;
      // Out of the editable text the browser would follow it to the app's origin: handleClick opens it from the API.
      link.addEventListener('click', (event) => event.preventDefault());
      shown.replaceWith(link);
      shown = link;
    });
    for (const [name, value] of Object.entries(mergeAttributes(options, HTMLAttributes)))
      if (value != null) shown.setAttribute(name, String(value));
    shown.setAttribute('src', imageSrc(src ?? '', baseURL));
    dom.append(shown);
    return {
      dom,
      // On the image itself, not the wrapper: the editor theme outlines a selected img.
      selectNode: () => shown.classList.add('ProseMirror-selectednode'),
      deselectNode: () => shown.classList.remove('ProseMirror-selectednode'),
    };
  };
}

/**
 * The images of a note: pasting or dropping one sends it to the API with upload, which gives what the
 * markdown cites, or null when it failed (and said so). Any other file goes the same way and becomes a link to it.
 */
export function noteImage(baseURL: string, upload: (file: File) => Promise<string | null>) {
  return Image.extend({
    addAttributes() {
      return {
        ...this.parent?.(),
        src: { default: null, parseHTML: (element) => citedSrc(element.getAttribute('src') ?? '', baseURL) || null },
        size: {
          default: null,
          parseHTML: (element) => imageSize(element.dataset.size),
          renderHTML: ({ size }) => (size ? { 'data-size': size, class: `note-image-${size}` } : {}),
        },
      };
    },

    parseMarkdown(token, helpers) {
      const node = this.parent!(token, helpers) as JSONContent;
      const size = imageSize(node.attrs?.title);
      return size ? { ...node, attrs: { ...node.attrs, title: null, size } } : node;
    },

    renderMarkdown(node, helpers, context) {
      const size = node.attrs?.size;
      return this.parent!(size ? { ...node, attrs: { ...node.attrs, title: size } } : node, helpers, context) as string;
    },

    renderHTML({ HTMLAttributes }) {
      return [
        'img',
        mergeAttributes(this.options.HTMLAttributes, HTMLAttributes, {
          src: imageSrc(HTMLAttributes.src ?? '', baseURL),
        }),
      ];
    },

    addNodeView() {
      return imageView(baseURL, this.options.HTMLAttributes);
    },

    addProseMirrorPlugins() {
      return [filesPlugin(this.editor, baseURL, upload)];
    },
  });
}
