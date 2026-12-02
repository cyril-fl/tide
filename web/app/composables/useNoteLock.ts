import type { ItemDetail } from '~/types/items';

/** Locks or unlocks the note: what is typed before goes first, the API refuses it once locked. */
export function useNoteLock(
  id: Ref<string | undefined>,
  readonly: Ref<boolean>,
  saver: ReturnType<typeof createSaver>,
) {
  const api = useApi();
  const nuxtApp = useNuxtApp();

  return async function toggleLock() {
    await saver.flush();
    const note = await api<ItemDetail>(`/api/notes/${id.value}`, {
      method: 'PATCH',
      body: { readonly: !readonly.value },
    });
    readonly.value = !!note.readonly;
    await nuxtApp.callHook('note:changed', id.value);
  };
}
