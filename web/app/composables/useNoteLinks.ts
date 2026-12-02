import type { Range } from '@tiptap/core';
import type { EditorState } from '@tiptap/pm/state';
import type { ItemDetail, NoteRef } from '~/types/items';
import NoteEmbed from '~/components/NoteEmbed.vue';

/** The links of the note editor: web links and their cards, [[links]] to the other notes and [[#links]] to its own headings, ![[embeds]] of the other notes. id: the note, left out of the [[ menu. */
export function useNoteLinks(id: Ref<string | undefined>): EditorModule {
  const { icons } = useIcons();
  const { t } = useI18n();
  const api = useApi();
  const toast = useToast();
  const split = useSplit();
  const webLinks = useWebLinks();
  const pending = usePendingLinks(id);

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
  const { has } = usePro();
  const noteItems = computed(() =>
    linkTargets(
      notes.value,
      id.value,
      has('linkSuggestions') ? neighbors.value?.neighbors : undefined,
      search.value,
    ).map((note) => ({
      kind: 'wikiLink',
      label: note.title,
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

  // A click opens a web link or a card, a [[link]] its note; the size menu is on a right click.
  function openLink(event: MouseEvent) {
    const web = (event.target as HTMLElement).closest<HTMLElement>('a[href]:not([data-wikilink])');
    if (web && isCardLink(web.getAttribute('href'))) {
      event.preventDefault();
      return webLinks.open(web.getAttribute('href')!);
    }
    const link = (event.target as HTMLElement).closest<HTMLElement>('a[data-wikilink]');
    if (!link) return;
    event.preventDefault();
    const own = link.dataset.wikilink!.trim();
    if (own.startsWith('#')) {
      const heading = [...link.closest('.ProseMirror')!.querySelectorAll('h1, h2, h3, h4, h5, h6')].find((el) =>
        sameHeading(el.textContent ?? '', own.slice(1)),
      );
      if (heading) return heading.scrollIntoView({ behavior: 'smooth', block: 'start' });
      return toast.add({
        title: t('note.missingHeading'),
        description: t('note.missingHeadingDescription', { target: own.slice(1) }),
        color: 'warning',
      });
    }
    const heading = link.dataset.heading ? `#${encodeURIComponent(link.dataset.heading)}` : '';
    const panel = link.closest<HTMLElement>('[data-panel]')?.dataset.panel;
    if (link.dataset.note && (event.metaKey || event.ctrlKey) && split.can.value)
      return split.openOther(link.dataset.note, link.dataset.heading);
    if (link.dataset.note && panel) return split.openHere(link.dataset.note, panel, heading);
    if (link.dataset.note) return navigateTo(`/notes/${link.dataset.note}${heading}`);
    const target = link.dataset.wikilink!.split('#')[0]!.trim();
    const paths = pending.candidates(target).map((note) => note.path);
    toast.add(
      paths.length > 1
        ? {
            title: t('note.ambiguousLink'),
            description: t('note.ambiguousLinkDescription', { target, paths: paths.join(', ') }),
            color: 'info',
          }
        : {
            title: t('note.pendingLink'),
            description: t('note.pendingLinkDescription', { target }),
            color: 'warning',
          },
    );
  }

  return {
    ...webLinks.module,
    extensions: [WikiLink, pending.AmbiguousLinks, noteEmbed(NoteEmbed), ...webLinks.module.extensions],
    handlers: {
      // After ![[ the note is embedded: the ! goes with the typed text.
      wikiLink: command((editor, item: { label: string; id: string | null; heading?: string }) => {
        const { from } = editor.state.selection;
        const embed = !!item.id && editor.state.doc.textBetween(Math.max(from - 1, 0), from) === '!';
        return editor
          .chain()
          .focus()
          .deleteRange(embed ? { from: from - 1, to: from } : { from, to: from })
          .insertContent([
            {
              type: embed ? 'noteEmbed' : 'wikiLink',
              attrs: { target: item.label, id: item.id, heading: item.heading ?? null },
            },
            { type: 'text', text: ' ' },
          ]);
      }),
      ...webLinks.module.handlers,
    },
    menus: [
      {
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
      },
    ],
    onClick: openLink,
  };
}
