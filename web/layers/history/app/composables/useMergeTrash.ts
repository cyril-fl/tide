import type { ItemDetail, LineChange, User } from '~/types/items';

/** The account's choice after a merge (after_merge): the fork kept or sent to the trash. */
export function useMergeTrash() {
  const { t } = useI18n();
  const api = useApi();
  const patchMe = usePatchMe();
  const { confirmMerge } = useDialogs();
  const me = useNuxtData<User>('me').data;

  // Whether the fork goes to the trash: the merge dialog shows what the text becomes and asks, unless the account chose
  // for good (after_merge) or a merge again after a 409 already asked (chosen). Undefined once cancelled.
  async function trashFork(fork: ItemDetail, before: string, after: string, chosen?: boolean) {
    const trash = chosen ?? me.value?.after_merge === 'delete';
    if (chosen !== undefined || (me.value?.after_merge ?? 'ask') !== 'ask') return trash;
    const changes = await api<LineChange[]>('/api/diff', { method: 'POST', body: { before, after } });
    const choice = await confirmMerge({ fork: displayTitle(fork.item.title, t('untitled')), changes, trash: false });
    if (!choice) return;
    if (choice.remember) await patchMe({ after_merge: choice.trash ? 'delete' : 'keep' });
    return choice.trash;
  }

  return trashFork;
}
