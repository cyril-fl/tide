import { Extension } from '@tiptap/core';
import type { Node as ProseMirrorNode } from '@tiptap/pm/model';
import { Plugin, PluginKey, type EditorState } from '@tiptap/pm/state';
import { Decoration, DecorationSet } from '@tiptap/pm/view';
import type { NoteRef } from '~/types/items';

// The target of a waiting [[link]], its heading left out.
function waitingTarget(node: ProseMirrorNode) {
  return node.type.name === 'wikiLink' && !node.attrs.id ? (node.attrs.target.split('#')[0].trim() as string) : '';
}

/** The waiting [[links]] of the note editor, those without a note yet: candidates gives the notes each could mean, AmbiguousLinks marks those several notes answer. id: the note, never a candidate. */
export function usePendingLinks(id: Ref<string | undefined>) {
  const api = useApi();

  // The other notes the API would pick from, by path or by title whatever its case, an original before its forks
  // (they keep its title), as linknotes.Resolve.
  function candidates(notes: NoteRef[], target: string) {
    const named = notes.filter(
      (note) =>
        note.id !== id.value &&
        (target.startsWith('/') ? note.path === target : note.title.toLowerCase() === target.toLowerCase()),
    );
    const originals = named.filter((note) => !note.fork);
    return originals.length ? originals : named;
  }

  // The waiting [[links]] of the text: the notes the API would pick from are read for their targets alone.
  const waiting = ref<string[]>([]);
  const { data: pending } = useLazyAsyncData(
    'link-candidates',
    async () =>
      new Map(
        await Promise.all(
          waiting.value.map(
            async (target) =>
              [
                target,
                candidates(await api<NoteRef[]>('/api/notes', { query: { q: target }, quiet: true }), target),
              ] as const,
          ),
        ),
      ),
    { watch: [waiting] },
  );
  const pendingCandidates = (target: string) => pending.value?.get(target) ?? [];

  // A waiting [[link]] that several notes answer gets wikilink-ambiguous, redrawn when the notes change.
  const ambiguousKey = new PluginKey('ambiguousLinks');
  const AmbiguousLinks = Extension.create({
    name: 'ambiguousLinks',
    addProseMirrorPlugins() {
      return [
        new Plugin({
          key: ambiguousKey,
          view: (view) => {
            const collect = (state: EditorState) => {
              const targets = new Set<string>();
              state.doc.descendants((node) => {
                const target = waitingTarget(node);
                if (target) targets.add(target);
              });
              const sorted = [...targets].sort();
              if (sorted.join('\n') !== waiting.value.join('\n')) waiting.value = sorted;
            };
            collect(view.state);
            return {
              update: (view) => collect(view.state),
              destroy: watch(pending, () => view.dispatch(view.state.tr.setMeta(ambiguousKey, true))),
            };
          },
          props: {
            decorations: (state) => {
              const decorations: Decoration[] = [];
              state.doc.descendants((node, pos) => {
                const target = waitingTarget(node);
                if (target && pendingCandidates(target).length > 1)
                  decorations.push(Decoration.node(pos, pos + node.nodeSize, { class: 'wikilink-ambiguous' }));
              });
              return DecorationSet.create(state.doc, decorations);
            },
          },
        }),
      ];
    },
  });

  return { AmbiguousLinks, candidates: pendingCandidates };
}
