import type { Editor } from '@tiptap/vue-3';
import type { LinkSize } from '~/utils/linkCard';
import LinkCard from '~/components/note/LinkCard.vue';

const ALLOWED_LINKS = ['http', 'https', 'mailto'];

/** The web links of the note editor and their cards: added from the toolbar, resized from their menu, opened by open. */
export function useWebLinks() {
  const { icons } = useIcons();
  const { t } = useI18n();
  const { prompt } = useDialogs();

  async function askLink(editor: Editor) {
    const current = editor.getAttributes('link').href as string | undefined;
    if (current) return editor.chain().focus().unsetLink().run();

    const href = await prompt({
      title: t('note.addLink'),
      placeholder: t('note.linkPlaceholder'),
      action: t('common.add'),
    });
    if (!href) return;
    const { from, to } = editor.state.selection;
    editor
      .chain()
      .focus()
      .insertContent(linkContent(toHref(href), editor.state.doc.textBetween(from, to)))
      .run();
  }

  // A link swapped in place to another size, the same href and text.
  function setLinkSize(editor: Editor, size: LinkSize) {
    const card = editor.isActive('linkCard') && editor.getAttributes('linkCard');
    if (card)
      return editor
        .chain()
        .focus()
        .insertContent(linkContent(card.href, card.text, size));
    if (size === 'hyperlink') return editor.chain();
    const href = editor.getAttributes('link').href as string;
    editor.chain().focus().extendMarkRange('link').run();
    const { from, to } = editor.state.selection;
    return editor.chain().insertContent(linkContent(href, editor.state.doc.textBetween(from, to), size));
  }

  function linkSizeHandler(size: LinkSize) {
    return command(
      (editor) => setLinkSize(editor, size),
      (editor) => (size === 'hyperlink' ? editor.isActive('link') : editor.isActive('linkCard', { size })),
    );
  }

  function open(href?: string) {
    // A mail link opens the mail app: a new tab would stay empty.
    if (href && isMailLink(href)) window.location.href = href;
    else if (isCardLink(href)) window.open(href, '_blank', 'noopener');
  }

  const module = {
    extensions: [linkCard(LinkCard)],
    starterKit: {
      link: {
        openOnClick: false,
        // Autolink asks with the text as typed: an email or a domain has no scheme yet, it gets mailto: or https:.
        isAllowedUri: (url: string, ctx: { defaultValidate: (url: string) => boolean }) => {
          const scheme = /^([a-z][a-z0-9+.-]*):/i.exec(url)?.[1];
          return (!scheme || ALLOWED_LINKS.includes(scheme.toLowerCase())) && ctx.defaultValidate(url);
        },
      },
    },
    handlers: {
      link: command(
        (editor) => {
          askLink(editor);
          return editor.chain();
        },
        (editor) => editor.isActive('link'),
      ),
      linkHyperlink: linkSizeHandler('hyperlink'),
      linkMini: linkSizeHandler('mini'),
      linkLarge: linkSizeHandler('large'),
    },
    // Its size menu, on a right click or a long press over a web link or a card, like the menu of Apple Notes.
    bubbles: [
      {
        pluginKey: 'linkMenu',
        items: [
          [
            { kind: 'linkHyperlink', icon: icons.link, tooltip: { text: t('note.linkHyperlink') } },
            { kind: 'linkMini', icon: icons.linkMini, tooltip: { text: t('note.linkMini') } },
            { kind: 'linkLarge', icon: icons.linkLarge, tooltip: { text: t('note.linkLarge') } },
          ],
        ],
        shouldShow: ({ editor }) =>
          editor.isActive('linkCard') || (editor.isActive('link') && isCardLink(editor.getAttributes('link').href)),
        contextMenu: true,
      },
    ],
  } satisfies EditorModule;

  return { open, module };
}
