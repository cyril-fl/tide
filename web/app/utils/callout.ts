import { Blockquote } from '@tiptap/extension-blockquote';
import type { JSONContent } from '@tiptap/core';
import type { Node } from '@tiptap/pm/model';
import { Plugin, PluginKey, Selection } from '@tiptap/pm/state';
import { Decoration, DecorationSet, type EditorView } from '@tiptap/pm/view';

const MARKER = /^\[!([a-z-]+)\]([+-]?)[ \t]*/i;

/** The callouts of Obsidian and GitHub (> [!note]): a blockquote that keeps its type, and its title when the marker has one on its line. */
export const Callout = Blockquote.extend<{ labels: Record<string, string>; foldLabel: string }>({
  addOptions() {
    return { ...this.parent!(), labels: {}, foldLabel: '' };
  },

  addAttributes() {
    return {
      callout: {
        default: null,
        parseHTML: (element) => element.getAttribute('data-callout'),
        // The type named in the account's language above the callout, as written when it has no label.
        renderHTML: (attributes) =>
          attributes.callout
            ? {
                'data-callout': attributes.callout,
                'data-label': this.options.labels[attributes.callout.toLowerCase()] ?? attributes.callout,
              }
            : {},
      },
      titled: { default: false, rendered: false },
      // Obsidian's fold sign after the marker: - folded when the note opens, + open; none, it does not fold.
      fold: { default: null, rendered: false },
    };
  },

  parseMarkdown(token, helpers) {
    const node = this.parent!(token, helpers) as JSONContent;
    const first = node.content?.[0];
    const text = first?.type === 'paragraph' ? first.content?.[0] : undefined;
    const marker = text?.type === 'text' && text.marks === undefined ? text.text?.match(MARKER) : null;
    if (!marker) return node;

    const rest = text!.text!.slice(marker[0].length);
    // A title that starts with a mark (> [!note] **Title**) is in the next node.
    const titled = rest === '' ? first!.content!.length > 1 : !rest.startsWith('\n');
    node.attrs = { ...node.attrs, callout: marker[1], titled, fold: marker[2] || null };
    const after = rest.replace(/^\n/, '');
    if (after) text!.text = after;
    else first!.content!.shift();
    // A marker alone in its paragraph leaves nothing to show.
    if (!first!.content!.length && node.content!.length > 1) node.content!.shift();
    // A foldable callout's title is a block of its own, the one left when it folds.
    else if (titled && marker[2]) node.content!.splice(0, 1, ...splitFirstLine(first!));
    return node;
  },

  renderMarkdown(node, helpers, context) {
    const quote = this.parent!(node, helpers, context) as string;
    const { callout, titled, fold } = node.attrs ?? {};
    if (!callout) return quote;
    const head = `> [!${callout}]${fold ?? ''}`;
    // The title's block back on the marker's line, its body right under it, as Obsidian writes it.
    if (titled && fold)
      return quote.replace(/^> ?([^\n]*)(\n>\n)?/, (_, title, gap) => `${head} ${title}${gap ? '\n' : ''}`);
    return titled ? quote.replace(/^> ?/, `${head} `) : `${head}\n${quote}`;
  },

  addProseMirrorPlugins() {
    return [...(this.parent?.() ?? []), foldPlugin(this.options.foldLabel)];
  },
});

/** A paragraph cut after its first line: the line, then the rest if any. */
function splitFirstLine(paragraph: JSONContent): JSONContent[] {
  const inline = paragraph.content ?? [];
  const at = inline.findIndex((child) => child.type === 'text' && child.text?.includes('\n'));
  if (at < 0) return [paragraph];
  const cut = inline[at]!.text!.indexOf('\n');
  const before = { ...inline[at]!, text: inline[at]!.text!.slice(0, cut) };
  const after = { ...inline[at]!, text: inline[at]!.text!.slice(cut + 1) };
  const line = [...inline.slice(0, at), before].filter((child) => child.text !== '');
  const rest = [after, ...inline.slice(at + 1)].filter((child) => child.text !== '');
  return [{ ...paragraph, content: line }, ...(rest.length ? [{ ...paragraph, content: rest }] : [])];
}

const foldKey = new PluginKey<Set<number>>('calloutFold');

/** Whether a foldable callout folds to its label alone: no title of its own, and not the disclosure, whose title is its first block. */
function bare(node: Node) {
  return !node.attrs.titled && node.attrs.callout?.toLowerCase() !== 'details';
}

/** Whether the callout at pos shows its title alone: its sign, unless the reader flipped it in this editor. */
function folded(node: Node, pos: number, flipped: Set<number>) {
  return (node.attrs.fold === '-') !== flipped.has(pos);
}

/**
 * Folds the callouts that have a sign (> [!note]- or +) to their first block, behind a chevron. Which ones the reader
 * flipped is kept in the editor alone, never in the note: the sign alone says how it opens.
 */
function foldPlugin(foldLabel: string) {
  return new Plugin<Set<number>>({
    key: foldKey,
    state: {
      init: () => new Set(),
      apply(tr, previous, _old, state) {
        const flipped = new Set<number>();
        for (const pos of previous) {
          const mapped = tr.mapping.mapResult(pos, 1);
          if (!mapped.deleted) flipped.add(mapped.pos);
        }
        const flip = tr.getMeta(foldKey) as number | undefined;
        if (flip !== undefined) {
          if (!flipped.delete(flip)) flipped.add(flip);
          return flipped;
        }
        // A cursor brought into a folded body (arrows, search, Enter after the title) opens it.
        const { $from } = state.selection;
        for (let depth = $from.depth; depth > 0; depth--) {
          const node = $from.node(depth);
          const pos = $from.before(depth);
          if (node.attrs.fold && (bare(node) || $from.index(depth) > 0) && folded(node, pos, flipped)) {
            if (!flipped.delete(pos)) flipped.add(pos);
          }
        }
        return flipped;
      },
    },
    props: {
      decorations(state) {
        const flipped = foldKey.getState(state)!;
        const decorations: Decoration[] = [];
        state.doc.descendants((node, pos) => {
          if (node.type.name !== 'blockquote' || !node.attrs.fold) return;
          const shut = folded(node, pos, flipped);
          const label = bare(node);
          decorations.push(
            Decoration.node(pos, pos + node.nodeSize, {
              'data-folded': String(shut),
              ...(label && { 'data-bare': '' }),
            }),
          );
          // Inside a title that holds text, so it sits on its first line; before the block otherwise.
          const offset = !label && node.firstChild?.isTextblock ? 2 : 1;
          decorations.push(
            Decoration.widget(pos + offset, (view, getPos) => chevron(view, getPos, offset, shut, foldLabel, label), {
              key: `fold-${pos}-${shut}-${label}`,
              side: -1,
              ignoreSelection: true,
              stopEvent: () => true,
            }),
          );
        });
        return DecorationSet.create(state.doc, decorations);
      },
    },
  });
}

/** The button before a foldable callout's title; folding moves a cursor out of the body it hides. */
function chevron(
  view: EditorView,
  getPos: () => number | undefined,
  offset: number,
  shut: boolean,
  label: string,
  bareCallout: boolean,
) {
  const button = document.createElement('button');
  button.type = 'button';
  button.className = 'callout-fold';
  button.contentEditable = 'false';
  button.setAttribute('aria-expanded', String(!shut));
  if (label) button.setAttribute('aria-label', label);
  // On mousedown, or the editor takes the click as a cursor move first.
  button.addEventListener('mousedown', (event) => {
    event.preventDefault();
    const at = getPos();
    if (at === undefined) return;
    const pos = at - offset;
    const { state } = view;
    const node = state.doc.nodeAt(pos);
    if (!node) return;
    const tr = state.tr.setMeta(foldKey, pos).setMeta('addToHistory', false);
    // A bare callout's body is all of it: the cursor goes before the box.
    const bodyStart = bareCallout ? pos + 1 : pos + 1 + node.firstChild!.nodeSize;
    if (!shut && state.selection.to > bodyStart && state.selection.from < pos + node.nodeSize) {
      tr.setSelection(Selection.near(state.doc.resolve(bareCallout ? pos : bodyStart - 1), -1));
    }
    view.dispatch(tr);
  });
  return button;
}
