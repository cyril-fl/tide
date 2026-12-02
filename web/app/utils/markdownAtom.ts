import type { NodeConfig } from '@tiptap/vue-3';

type Attrs = Record<string, string | null>;

/**
 * What a note embed and a link card share: an inline atom that is its own markdown, read by read at the start of
 * the text and written back by write, copied as that markdown too. Its attributes are the keys of defaults, which
 * the token of read carries. Priority 1000: before the [[link]] rules and the link mark's paste handler.
 */
export function markdownAtom(
  name: string,
  defaults: Attrs,
  start: (src: string) => number,
  read: (src: string) => object | undefined,
  write: (attrs: Attrs) => string,
) {
  const keys = Object.keys(defaults);
  const attrsOf = (attrs?: Record<string, unknown>) =>
    Object.fromEntries(keys.map((key) => [key, attrs?.[key] ?? defaults[key]])) as Attrs;

  return {
    name,
    group: 'inline',
    inline: true,
    atom: true,
    priority: 1000,
    addAttributes: () => Object.fromEntries(keys.map((key) => [key, { default: defaults[key] }])),
    renderText: ({ node }) => write(attrsOf(node.attrs)),
    markdownTokenName: name,
    markdownTokenizer: { name, level: 'inline', start, tokenize: read },
    parseMarkdown: (token, helpers) =>
      helpers.createNode(name, Object.fromEntries(keys.map((key) => [key, token[key]]))),
    renderMarkdown: (node) => write(attrsOf(node.attrs)),
  } satisfies Partial<NodeConfig>;
}
