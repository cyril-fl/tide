import type { ItemDetail } from '~/types/items';
import type { Changes } from '~/utils/saver';

/** What is not sent yet of a note stays on the device (#265): a reload or a tab the phone kills sends it when the note opens again. */
export function useNoteDraft(id: Ref<string | undefined>) {
  const toast = useToast();
  const { t } = useI18n();

  return {
    /** Keeps what the saver has not sent, with the version and the text it was typed over: the 409 merge reads both. */
    keep(changes: Changes | null, version: string | undefined, base: string) {
      if (id.value) keepDraft(id.value, changes && { ...changes, version, base });
    },
    /** The text a reload left unsent, forgotten when the API already has it (its keepalive went before the reload). */
    unsent(note: ItemDetail) {
      const draft = readDraft(note.item.id);
      if (draft?.content !== note.content) return draft;
      keepDraft(note.item.id, null);
      return null;
    },
    /** The note could not be read (deleted elsewhere): its text not sent stays on the device, and says so. */
    lost(noteId: string) {
      if (readDraft(noteId)) toast.add({ title: t('note.draftKept'), color: 'warning' });
    },
  };
}
