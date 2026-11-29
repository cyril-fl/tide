/** The menu after / in the note editor: turns the line into a heading, a list, a code block… with the handlers Nuxt UI already has, plus a formula and a diagram. */
export function useNoteSlash(): EditorModule {
  const { icons } = useIcons();
  const { t } = useI18n();

  return {
    feature: 'slashCommands',
    handlers: {
      formula: command((editor) => editor.chain().focus().setCodeBlock({ language: 'math' })),
      diagram: command((editor) => editor.chain().focus().setCodeBlock({ language: 'mermaid' })),
    },
    menus: [
      {
        char: '/',
        pluginKey: 'slashMenu',
        items: [
          { kind: 'paragraph', label: t('note.paragraph'), icon: icons.paragraph },
          ...([1, 2, 3, 4, 5, 6] as const).map((level) => ({
            kind: 'heading' as const,
            level,
            group: t('note.headings'),
            label: t('note.heading', { level }),
            icon: icons[`heading${level}`],
          })),
          { kind: 'bulletList', group: t('note.lists'), label: t('note.bulletList'), icon: icons.list },
          { kind: 'orderedList', group: t('note.lists'), label: t('note.orderedList'), icon: icons.orderedList },
          { kind: 'taskList', group: t('note.lists'), label: t('note.taskList'), icon: icons.taskList },
          { kind: 'blockquote', label: t('note.quote'), icon: icons.quote },
          { kind: 'codeBlock', label: t('note.codeBlock'), icon: icons.codeBlock },
          { kind: 'horizontalRule', label: t('note.divider'), icon: icons.divider },
          { kind: 'formula', label: t('note.formula'), icon: icons.formula },
          { kind: 'diagram', label: t('note.diagram'), icon: icons.diagram },
        ],
      },
    ],
  };
}
