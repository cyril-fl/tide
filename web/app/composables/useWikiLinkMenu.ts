import type { Range } from '@tiptap/core';
import type { EditorState } from '@tiptap/pm/state';
import type { ItemDetail, NoteRef } from '~/types/items';

/** The menu typed [[ in the note editor: the notes to link to, [[Note# their headings, [[# the note's own. id: the note, left out of it. */
export function useWikiLinkMenu(id: Ref<string | undefined>) {
  const { icons } = useIcons();
  const api = useApi();

  // The notes offered after [[, found by the API on the text before #: the whole list weighs 7 MB at 50,000 notes (#150).
  // Picked, the link points to the note's id right away.
  const query = ref('');
  const search = refDebounced(
    computed(() => query.value.split('#')[0]!.trim()),
    150,
  );
  const { data: notes } = useLazyAsyncData(
    'link-notes',
    () => api<NoteRef[]>('/api/notes', { query: { q: search.value }, quiet: true }),
    { watch: [search] },
  );
  const { data: neighbors } = useNeighbors(id);
  const { has } = usePlan();
  const noteItems = computed(() =>
    linkTargets(
      notes.value,
      id.value,
      has('linkSuggestions') ? neighbors.value?.neighbors : undefined,
      search.value,
    ).map((note) => ({
      kind: 'wikiLink',
      // A fork by its number too, as its link and its path name it (Recipe@2).
      label: note.fork ? `${note.title}@${note.fork}` : note.title,
      description: note.path,
      icon: icons.note,
      id: note.id,
    })),
  );

  // [[Note# offers the headings of that note, read as soon as the text names it.
  const headingNote = computed(() => {
    const name = query.value.split('#')[0]!.trim().toLowerCase();
    return noteItems.value.find((note) => note.label.toLowerCase() === name);
  });
  const headings = ref<string[]>([]);
  // By id: a save refreshes the notes, the same note comes back as a new item.
  watch(
    () => headingNote.value?.id,
    async (noteId) => {
      headings.value = [];
      if (!noteId) return;
      const detail = await api<ItemDetail>(`/api/notes/${noteId}`, { quiet: true }).catch(() => undefined);
      if (headingNote.value?.id === noteId) headings.value = headingsOf(detail?.content ?? '');
    },
  );
  // [[# offers the headings of the note itself, read from the text being written.
  const ownHeadings = ref<string[]>([]);
  // The menu does not filter its items: it reads them on a key only, before the API answers. The headings are filtered here.
  const linkItems = computed(() => {
    const hash = query.value.indexOf('#');
    if (hash < 0) return noteItems.value;
    const typed = query.value.slice(hash + 1).toLowerCase();
    const holding = (list: string[]) => list.filter((heading) => heading.toLowerCase().includes(typed));
    if (hash === 0)
      return holding(ownHeadings.value).map((heading) => ({
        kind: 'wikiLink',
        label: `#${heading}`,
        icon: icons.heading1,
        id: null,
      }));
    const note = headingNote.value;
    if (!note) return [];
    return holding(headings.value).map((heading) => ({
      ...note,
      label: `${note.label}#${heading}`,
      icon: icons.heading1,
      heading,
    }));
  });

  return {
    char: '[[',
    pluginKey: 'wikiLinkMenu',
    items: linkItems,
    // TODO: patches/ makes @nuxt/ui 4.12 pass ignoreFilter to its menu, drop the patch once Nuxt UI does.
    ignoreFilter: true,
    suggestion: {
      allowSpaces: true,
      // ![[ embeds the note picked.
      allowedPrefixes: [' ', '!'],
      // The typed text is read here, for the search and the headings after #.
      allow: ({ state, range }: { state: EditorState; range: Range }) => {
        query.value = state.doc.textBetween(range.from + 2, range.to);
        if (query.value.startsWith('#')) {
          const headings: string[] = [];
          state.doc.forEach((node) => {
            if (node.type.name === 'heading' && node.textContent) headings.push(node.textContent);
          });
          if (headings.join('\n') !== ownHeadings.value.join('\n')) ownHeadings.value = headings;
        }
        // A ] closes the link typed by hand: the menu closes, or it would leave brackets behind ![[Note]].
        return !query.value.includes(']');
      },
    },
  } satisfies EditorMenu;
}
