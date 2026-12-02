import type { Editor } from '@tiptap/vue-3';

/** The note editor's state the renaming reads and writes. */
type RenamedNote = {
  /** The editor's note is the one of the address. */
  current: () => boolean | undefined;
  title: Ref<string | undefined>;
  readonly: Ref<boolean>;
  touched: Ref<boolean>;
  /** The markdown of the source mode, undefined in the editor. */
  source: Ref<string | undefined>;
  onSource: (text: string) => void;
  editorRef: Readonly<ShallowRef<{ editor?: Editor } | null>>;
  outline: Ref<{ pos: number }[]>;
};

/**
 * The Cmd K palette renames the open note here, so the editor follows: its first heading takes the title, or one is added on top.
 * TODO: the marks and #tags of that heading are replaced too, keep them if renamed headings lose tags.
 */
export function useRenameNote(note: RenamedNote) {
  const { title, readonly, touched, source, editorRef, outline } = note;
  const { t } = useI18n();
  const { prompt } = useDialogs();
  const toast = useToast();
  const renaming = useState<(() => Promise<void>) | undefined>('rename-note');

  async function rename() {
    const next = (
      await prompt({ title: t('items.renameNote'), value: displayTitle(title.value, ''), action: t('common.rename') })
    )?.trim();
    if (!next || next === title.value) return;
    if (readonly.value) return void toast.add({ title: t('note.locked'), color: 'warning' });
    touched.value = true;
    if (source.value !== undefined) return note.onSource(retitle(source.value, next));
    const editor = editorRef.value?.editor;
    if (!editor) return;
    const { tr, doc, schema } = editor.state;
    const first = outline.value[0];
    const node = first && doc.nodeAt(first.pos);
    if (first && node) tr.insertText(next, first.pos + 1, first.pos + node.nodeSize - 1);
    else tr.insert(0, schema.nodes.heading!.create({ level: 1 }, schema.text(next)));
    editor.view.dispatch(tr);
  }
  watchEffect(() => note.current() && (renaming.value = rename));
  onBeforeUnmount(() => renaming.value === rename && (renaming.value = undefined));
}
