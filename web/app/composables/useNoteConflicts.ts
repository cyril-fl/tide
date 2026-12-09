import type { FetchError } from 'ofetch';
import type { ItemDetail } from '~/types/items';
import type { MergePart } from '~/utils/merge';
import type { Changes } from '~/utils/saver';

// The banner of a change made elsewhere while typing here: one at a time, gone once merged.
const CHANGED_LIVE = 'note-changed-live';

/** The note editor's state the changes made elsewhere read and write. */
type SharedNote = {
  id: Ref<string | undefined>;
  readonly: Ref<boolean>;
  failed: Ref<boolean>;
  saver: ReturnType<typeof createSaver>;
  /** The text on the API as the editor last saw it. */
  saved: () => string;
  /** The text on screen, typed or not. */
  typed: () => string;
  remember: (note: ItemDetail) => void;
  /** The note's path and parent. */
  place: (note: ItemDetail) => void;
  /** Replaces the text as if typed. */
  setText: (content: string) => void;
  /** The note as the API has it, shown without being sent again. */
  showText: (note: ItemDetail) => void;
};

/** A note changed elsewhere (another device, an agent, a change across notes): followed, or merged with the text typed here (#62, #78). */
export function useNoteConflicts(note: SharedNote) {
  const { id, readonly, failed, saver, saved, remember } = note;
  const { t } = useI18n();
  const api = useApi();
  const toast = useToast();
  const { resolveConflict } = useDialogs();
  const nuxtApp = useNuxtApp();
  // Once the API answered 409, nothing more is sent until merged.
  let stale = false;

  // A save refused: a 409 merges the text sent with the note as the API has it.
  function refused(error: unknown, changes: Changes) {
    stale = (error as FetchError).status === 409;
    if (stale && changes.content !== undefined) void mergeConflict(changes.content);
  }

  // After a 409 (#78): the note as the API has it now, merged by lines with the text typed here, from the text both started from.
  // Changes in different places merge on their own; in the same place the conflicts dialog asks, the text typed here kept in the history first.
  // The merged text then replaces the text as if typed. A locked note or a failure: the toast offers to reload.
  async function mergeConflict(mine: string) {
    toast.remove(CHANGED_LIVE);
    try {
      const current = await api<ItemDetail>(`/api/notes/${id.value}`, { quiet: true });
      if (current.readonly) throw new Error('locked on another device');
      const { parts } = await api<{ parts: MergePart[] }>('/api/merge', {
        method: 'POST',
        body: { base: saved(), mine, theirs: current.content ?? '', kind: 'plain' },
        quiet: true,
      });
      let text = mergedText(parts);
      if (parts.some((part) => !('lines' in part))) {
        await api(`/api/notes/${id.value}/versions`, { method: 'POST', body: { content: mine }, quiet: true });
        text = (await resolveConflict(parts)) ?? text;
      } else toast.add({ title: t('note.merged'), color: 'success' });
      remember(current);
      saver.take(); // Refused, the merged text replaces it.
      stale = false;
      failed.value = false;
      note.setText(text);
    } catch {
      const actions = [{ label: t('note.reload'), onClick: reloadStale }];
      toast.add({ title: t('note.changedElsewhere'), color: 'error', duration: 0, actions });
    }
  }

  // When the merge fails (#78): the text typed here is kept as a version marked conflict, then the page reads the note again from the API.
  // Not kept, nothing reloads: the text stays on screen, the toast of useApi says why.
  async function reloadStale() {
    const content = note.typed();
    try {
      await api(`/api/notes/${id.value}/versions`, { method: 'POST', body: { content }, tooLarge: t('note.tooLarge') });
    } catch {
      return;
    }
    saver.take(); // Refused anyway: closing the page must not send it again, nor the next opening.
    if (id.value) keepDraft(id.value, null);
    location.reload();
  }

  // The note moved from the Cmd K palette or locked from a menu: its path and lock follow when the views read again, without holding them up, and its version when its text is the one saved.
  const unhook = nuxtApp.hook('app:data:refresh', () => {
    if (!id.value) return;
    api<ItemDetail>(`/api/notes/${id.value}`, { quiet: true }).then(
      (current) => {
        note.place(current);
        readonly.value = !!current.readonly;
        if (current.content === saved()) remember(current);
        // Changed on the API (an agent, another device, a change across notes) while nothing typed here waits: the text follows, or a later edit would write the old one back.
        else if (saver.isIdle() && !stale) note.showText(current);
        // Typed meanwhile: the next save meets the 409 and merges both; the banner merges now.
        else if (!stale)
          toast.add({
            id: CHANGED_LIVE,
            title: t('note.changedLive'),
            color: 'warning',
            duration: 0,
            actions: [{ label: t('note.reload'), onClick: () => void saver.flush() }],
          });
      },
      () => {},
    );
  });
  onBeforeUnmount(unhook);

  return { stale: () => stale, refused };
}
