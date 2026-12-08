import type { Item, ItemDetail } from '~/types/items';

/** A fork of a note as saved, beside it, then opened: from the family tree or any note's menu, open to every plan.
 * It keeps the note's title, its number telling it apart. The note's editor, if open, saves first (note:flush). */
export function useForkNote() {
  const api = useApi();
  const nuxtApp = useNuxtApp();
  return async (id: string) => {
    await nuxtApp.callHook('note:flush', id);
    const saved = await api<ItemDetail>(`/api/notes/${id}`);
    const item = await api<Item>(`/api/notes/${id}/forks`, { method: 'POST', body: { content: saved.content ?? '' } });
    await navigateTo(`/notes/${item.id}`);
  };
}
