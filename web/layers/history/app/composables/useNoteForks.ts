import type { InjectionKey } from 'vue';
import type { FetchError } from 'ofetch';
import type { ForkOrigin, ItemDetail } from '~/types/items';
import type { MergePart } from '~/utils/merge';

/** The merge and rebase of the editor's note, provided by NoteEditor to the family tree and the bar of a fork. */
export const branchActions: InjectionKey<{
  mergeIn: (forkId: string) => Promise<void>;
  rebase: () => Promise<void>;
  unmerge: (forkId: string) => Promise<void>;
}> = Symbol('branchActions');

/** The note editor's state the branch actions read and write. */
type ForkedNote = {
  id: Ref<string | undefined>;
  readonly: Ref<boolean>;
  failed: Ref<boolean>;
  saver: ReturnType<typeof createSaver>;
  /** The note as the API saved it, shown without being sent again. */
  showSaved: (note: ItemDetail) => Promise<void>;
};

/** The forks of a note, merged like a merge request (#177), rebased (#180), from the family tree and the bar of a fork. */
export function useNoteForks(note: ForkedNote) {
  const { id, readonly, failed, saver, showSaved } = note;
  const { has } = usePlan();
  const { t } = useI18n();
  const api = useApi();
  const toast = useToast();
  const { resolveConflict } = useDialogs();
  const trashFork = useMergeTrash();
  // A merge's toast names the history only to the plans that show it.
  const keptIn = (key: string) => (has('noteHistory') ? key : `${key}NoHistory`);

  // The merged text, merged by the API, the conflicts asked in the conflicts dialog; undefined once cancelled.
  async function resolve(kind: 'fork' | 'rebase', base: string, mine?: string, theirs?: string) {
    const { parts } = await api<{ parts: MergePart[] }>('/api/merge', {
      method: 'POST',
      body: { base, mine: mine ?? '', theirs: theirs ?? '', kind },
    });
    return parts.every((part) => 'lines' in part) ? mergedText(parts) : await resolveConflict(parts, true);
  }

  // A fork into this note, like a merge request: a three-way merge by lines from the fork's base, its title line left
  // out, conflicts asked in the conflicts dialog, then the merge dialog shows what the text becomes and asks whether the
  // fork goes to the trash, unless the account chose for good (after_merge). The API saves it as a restore, the text
  // kept in the history, and moves the base to the fork's text, so a second merge does not replay these changes.
  // Changed meanwhile (409): merged again once, with the choice already made (chosen). From another note of the family
  // than the original (the fork itself, the tree), the original is opened once merged.
  async function mergeIn(forkId: string, chosen?: boolean): Promise<void> {
    const again = chosen === undefined;
    await saver.flush();
    if (failed.value) return;
    const origin = await api<ForkOrigin>(`/api/notes/${forkId}/fork`);
    const [fork, original] = await Promise.all([
      api<ItemDetail>(`/api/notes/${forkId}`),
      api<ItemDetail>(`/api/notes/${origin.fork_of}`),
    ]);
    if (original.readonly) return void toast.add({ title: t('fork.originLocked'), color: 'warning' });

    const content = await resolve('fork', origin.base, fork.content, original.content);
    if (content === undefined) return; // Cancelled: nothing saved.
    const trash = await trashFork(fork, original.content ?? '', content, chosen);
    if (trash === undefined) return;
    let saved: ItemDetail;
    try {
      saved = await api<ItemDetail>(`/api/notes/${forkId}/merge`, {
        method: 'POST',
        body: {
          content,
          base: fork.content ?? '',
          updated_at: original.item.updated_at ?? original.item.created_at,
          trash,
        },
        quiet: again ? [409] : false,
        conflict: {
          'trash or deleted': t('fork.originGone'),
          'read-only': t('fork.originLocked'),
          'changed elsewhere': t('fork.originChanged'),
        },
        tooLarge: t('note.tooLarge'),
      });
    } catch (error) {
      if (again && (error as FetchError).status === 409) return mergeIn(forkId, trash);
      return;
    }
    const title = t(keptIn(trash ? 'fork.mergedTrashed' : 'fork.merged'));
    // Elsewhere, the undo is in the original's menu: this editor, maybe of the trashed fork, cannot show it.
    if (origin.fork_of !== id.value) {
      await navigateTo(`/notes/${origin.fork_of}`);
      return void toast.add({ title, color: 'success' });
    }
    await showSaved(saved);
    const undo = { label: t('fork.undo'), onClick: () => void unmerge(forkId) };
    toast.add({ title, color: 'success', actions: [undo] });
  }

  // Undoes the last merge into this note, like git reset --hard HEAD~1 (#177): the note gets back its text from before
  // it, kept in its history, and the fork its base and its place out of the trash, so the next merge offers again what
  // that one refused. Refused (409) once the note was written since.
  async function unmerge(forkId: string) {
    await saver.flush();
    let saved: ItemDetail;
    try {
      saved = await api<ItemDetail>(`/api/notes/${forkId}/unmerge`, {
        method: 'POST',
        conflict: {
          'no merge': t('fork.noMerge'),
          'trash or deleted': t('fork.originGone'),
          'read-only': t('fork.originLocked'),
          'changed elsewhere': t('fork.originWritten'),
        },
      });
    } catch {
      return;
    }
    await showSaved(saved);
    toast.add({ title: t('fork.unmerged'), color: 'success' });
  }

  // The original's changes into its fork (#180), like a git rebase: the same three-way merge the other way, the fork keeping
  // its title. The API saves it as a restore, the fork's text kept in its history, and moves the base to the original's
  // text, so the next merge does not replay these changes, and drops the undo of the last merge. Changed meanwhile (409): again once.
  async function rebase(again = true): Promise<void> {
    await saver.flush();
    if (failed.value) return;
    if (readonly.value) return void toast.add({ title: t('note.locked'), color: 'warning' });
    const [origin, fork] = await Promise.all([
      api<ForkOrigin>(`/api/notes/${id.value}/fork`),
      api<ItemDetail>(`/api/notes/${id.value}`),
    ]);
    const original = await api<ItemDetail>(`/api/notes/${origin.fork_of}`, { quiet: [404] }).catch((error) => {
      if ((error as FetchError).status !== 404) throw error;
    });
    if (!original) return void toast.add({ title: t('fork.rebaseGone'), color: 'error' });

    const content = await resolve('rebase', origin.base, fork.content, original.content);
    if (content === undefined) return; // Cancelled: nothing saved.
    let saved: ItemDetail;
    try {
      saved = await api<ItemDetail>(`/api/notes/${id.value}/rebase`, {
        method: 'POST',
        body: { content, base: original.content ?? '', updated_at: fork.item.updated_at ?? fork.item.created_at },
        quiet: again ? [409] : false,
        conflict: { 'read-only': t('note.locked'), 'changed elsewhere': t('fork.changed') },
        tooLarge: t('note.tooLarge'),
      });
    } catch (error) {
      if (again && (error as FetchError).status === 409) return rebase(false);
      return;
    }
    await showSaved(saved);
    toast.add({ title: t(keptIn('fork.rebased')), color: 'success' });
  }

  return { mergeIn: (forkId: string) => mergeIn(forkId), rebase: () => rebase(), unmerge };
}

/** The states of a fork against its original, as git says them, a dot each in the family tree and its legend. */
export const branchStates = [
  { key: 'ahead', label: 'fork.legendAhead', dot: 'bg-success' },
  { key: 'behind', label: 'fork.legendBehind', dot: 'bg-warning' },
  { key: 'diverged', label: 'fork.legendDiverged', dot: 'bg-error' },
] as const;

/** The one state of a fork: changes to merge (ahead), to pull (behind), or both (diverged); none when in step. */
export const branchState = (branch?: { changed?: boolean; behind?: boolean }) =>
  branchStates.find(
    (state) =>
      state.key === (branch?.changed ? (branch.behind ? 'diverged' : 'ahead') : branch?.behind ? 'behind' : undefined),
  );
