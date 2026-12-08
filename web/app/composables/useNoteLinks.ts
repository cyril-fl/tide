import NoteEmbed from '~/components/note/NoteEmbed.vue';

/** The links of the note editor: web links and their cards, [[links]] to the other notes and [[#links]] to its own headings, ![[embeds]] of the other notes. id: the note, left out of the [[ menu. */
export function useNoteLinks(id: Ref<string | undefined>): EditorModule {
  const { t } = useI18n();
  const toast = useToast();
  const split = useSplit();
  const webLinks = useWebLinks();
  const pending = usePendingLinks(id);
  const menu = useWikiLinkMenu(id);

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
    menus: [menu],
    onClick: openLink,
  };
}
