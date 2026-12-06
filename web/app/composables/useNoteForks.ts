import type { DropdownMenuItem } from '@nuxt/ui';
import type { FetchError } from 'ofetch';
import type { ForkOrigin, Item, ItemDetail } from '~/types/items';
import type { MergePart } from '~/utils/merge';

/** The note editor's state the branch actions read and write. */
type ForkedNote = {
  id: Ref<string | undefined>;
  readonly: Ref<boolean>;
  failed: Ref<boolean>;
  saver: ReturnType<typeof createSaver>;
  /** The note as the API saved it, shown without being sent again. */
  showSaved: (note: ItemDetail) => Promise<void>;
  showHistory: () => void;
};

/** The forks of a note, merged from it like a merge request (#177), rebased (#180), and the footer menu holding them. */
export function useNoteForks(note: ForkedNote) {
  const { id, readonly, failed, saver, showSaved } = note;
  const { icons } = useIcons();
  const { has } = usePlan();
  const { locale, t } = useI18n();
  const api = useApi();
  const toast = useToast();
  const { resolveConflict } = useDialogs();
  const trashFork = useMergeTrash();
  const panel = useContextPanel();
  // A merge's toast names the history only to the plans that show it.
  const keptIn = (key: string) => (has('noteHistory') ? key : `${key}NoHistory`);
  // The forks of the note, merged from here like a merge request, and the one whose merge can be undone (#177).
  const { data: neighbors } = useNeighbors(id);

  // The history and the branch actions in one menu, the footer is short on a phone; the history is there without the panel.
  const branchMenu = computed<DropdownMenuItem[][]>(() => [
    [
      ...(has('noteHistory') && !panel.value
        ? [{ label: t('history.title'), icon: icons.history, onSelect: note.showHistory }]
        : []),
      { label: t('fork.create'), icon: icons.fork, onSelect: () => void fork() },
      ...(neighbors.value?.merged
        ? [{ label: t('fork.unmerge'), icon: icons.undo, onSelect: () => void unmerge(neighbors.value!.merged!) }]
        : []),
      ...(neighbors.value?.original.length
        ? [{ label: t('fork.rebase'), icon: icons.rebase, onSelect: () => void rebase() }]
        : []),
    ],
    // Top-level items, not a submenu: a fork chosen in a submenu sometimes left the merge dialog deaf to its first click.
    neighbors.value?.forks.length
      ? [
          { type: 'label', label: t('fork.merge') },
          ...neighbors.value.forks.map((item) => ({
            label: displayTitle(item.title, t('untitled')),
            icon: icons.merge,
            onSelect: () => void mergeIn(item.id),
          })),
        ]
      : [],
  ]);

  // The merged text, the conflicts asked in the conflicts dialog; undefined once cancelled.
  async function resolve(parts: MergePart[]) {
    return parts.every((part) => 'lines' in part) ? mergedText(parts) : await resolveConflict(parts, true);
  }

  // A fork into this note, like a merge request: a three-way merge by lines from the fork's base, its title line left
  // out, conflicts asked in the conflicts dialog, then the merge dialog shows what the text becomes and asks whether the
  // fork goes to the trash, unless the account chose for good (after_merge). The API saves it as a restore, the text
  // kept in the history, and moves the base to the fork's text, so a second merge does not replay these changes.
  // Changed meanwhile (409): merged again once, with the choice already made (chosen).
  async function mergeIn(forkId: string, chosen?: boolean): Promise<void> {
    const again = chosen === undefined;
    await saver.flush();
    if (failed.value) return;
    const [origin, fork, original] = await Promise.all([
      api<ForkOrigin>(`/api/notes/${forkId}/fork`),
      api<ItemDetail>(`/api/notes/${forkId}`),
      api<ItemDetail>(`/api/notes/${id.value}`),
    ]);
    if (original.readonly) return void toast.add({ title: t('fork.originLocked'), color: 'warning' });

    const content = await resolve(mergeFork(origin.base, fork.content ?? '', original.content ?? ''));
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
    await showSaved(saved);
    const undo = { label: t('fork.undo'), onClick: () => void unmerge(forkId) };
    toast.add({ title: t(keptIn(trash ? 'fork.mergedTrashed' : 'fork.merged')), color: 'success', actions: [undo] });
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

    const content = await resolve(rebaseFork(origin.base, fork.content ?? '', original.content ?? ''));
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

  // A fork of the text as saved, beside the note, titled like a fork from the history: open to every plan, the history to Pro.
  async function fork() {
    await saver.flush();
    if (failed.value) return;
    const saved = await api<ItemDetail>(`/api/notes/${id.value}`);
    const date = new Date(saved.item.updated_at ?? saved.item.created_at).toLocaleString(locale.value, {
      dateStyle: 'medium',
      timeStyle: 'short',
    });
    const title = t('history.forkTitle', { title: displayTitle(saved.item.title, t('untitled')), date });
    const item = await api<Item>(`/api/notes/${id.value}/forks`, {
      method: 'POST',
      body: { content: retitle(saved.content ?? '', title) },
    });
    await navigateTo(`/notes/${item.id}`);
  }

  return { branchMenu };
}
