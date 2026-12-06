import { TableKit } from '@tiptap/extension-table';

/** The tables of the note editor: one inserted from the / menu or the toolbar's grid, rows and columns added or removed from the handles of NoteTableHandles. */
export function useNoteTables(): EditorModule[] {
  const { icons } = useIcons();
  const { t } = useI18n();

  return [
    // For everyone, or editing a note without them would escape the tables written elsewhere. Markdown has no column widths: nothing to resize.
    { extensions: [TableKit.configure({ table: { resizable: false } })] },
    {
      feature: 'tables',
      handlers: {
        // A header row: a markdown table needs one.
        table: command((editor) => editor.chain().focus().insertTable({ rows: 3, cols: 3, withHeaderRow: true })),
      },
      // The grid of NoteTablePicker, drawn by NoteWriter in this slot; alone in its group, a phone does not fold it.
      toolbar: [[{ slot: 'table' }]],
      // Joins the / menu of useNoteSlash, or makes one if the account has only the tables.
      menus: [
        { char: '/', pluginKey: 'slashMenu', items: [{ kind: 'table', label: t('note.table'), icon: icons.table }] },
      ],
    },
  ];
}
