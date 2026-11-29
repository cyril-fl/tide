import type { EditorState } from '@tiptap/pm/state';
import type { Range } from '@tiptap/core';

/** The callouts of the note editor (> [!note]): a colored box with its type, inserted from the / menu. */
export function useNoteCallouts(): EditorModule[] {
  const { icons } = useIcons();
  const { t } = useI18n();
  const types = {
    note: icons.calloutNote,
    tip: icons.calloutTip,
    warning: icons.calloutWarning,
    danger: icons.calloutDanger,
  };

  const items: { callout: string; fold?: string; label: string; icon: string }[] = [
    ...Object.entries(types).map(([callout, icon]) => ({ callout, label: t(`note.callouts.${callout}`), icon })),
    // A disclosure: no box, its first block the title, folded when the note opens (> [!details]-).
    { callout: 'details', fold: '-', label: t('note.callouts.details'), icon: icons.chevronRight },
  ];

  return [
    // For everyone, or editing a note without them would escape the callouts written elsewhere (> \[!note\]).
    // Replaces the starter kit's blockquote: a quote without a marker stays a quote.
    {
      starterKit: { blockquote: false },
      extensions: [
        Callout.configure({
          labels: Object.fromEntries(Object.keys(types).map((type) => [type, t(`note.callouts.${type}`)])),
          foldLabel: t('note.foldCallout'),
        }),
      ],
    },
    {
      feature: 'callouts',
      handlers: {
        callout: command((editor, item) =>
          editor
            .chain()
            .focus()
            .wrapIn('blockquote', { callout: item.callout, fold: item.fold ?? null }),
        ),
        // After [! : the line's > goes, a quote's first line gives it the type, any other line is wrapped in one.
        calloutMark: command((editor, item) => {
          const attrs = { callout: item.callout, fold: item.fold ?? null };
          const { $from } = editor.state.selection;
          const firstOfQuote = $from.depth > 1 && $from.node(-1).type.name === 'blockquote' && $from.index(-1) === 0;
          const chain = editor
            .chain()
            .focus()
            .command(({ tr }) => {
              const { $from } = tr.selection;
              if (/^>\s?$/.test($from.parent.textBetween(0, $from.parentOffset))) tr.delete($from.start(), $from.pos);
              return true;
            });
          return firstOfQuote ? chain.updateAttributes('blockquote', attrs) : chain.wrapIn('blockquote', attrs);
        }),
      },
      menus: [
        {
          char: '/',
          pluginKey: 'slashMenu',
          items: items.map((item) => ({ ...item, kind: 'callout', group: t('note.callout') })),
        },
        {
          // Obsidian's way: > [! offers the types, found by their name or their marker.
          char: '[!',
          pluginKey: 'calloutMenu',
          items: items.map((item) => ({
            ...item,
            kind: 'calloutMark',
            description: `[!${item.callout}]${item.fold ?? ''}`,
          })),
          filterFields: ['label', 'description'],
          suggestion: {
            allowedPrefixes: null,
            allow: ({ state, range }: { state: EditorState; range: Range }) => {
              const $from = state.doc.resolve(range.from);
              return /^(>\s?)?$/.test($from.parent.textBetween(0, $from.parentOffset));
            },
          },
        },
      ],
    },
  ];
}
