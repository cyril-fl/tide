import type { Item, Pinned } from '~/types/items';

// What a card and a row share: the link, dragged anywhere, a drop target when a folder, and the dates.
export function useItemLink(link: Readonly<Ref<unknown>>, item: () => Item) {
  const { locale } = useI18n();
  const isFolder = computed(() => item().kind === 'folder');
  const pins = useNuxtData<Pinned[]>('pinned').data;
  const pinned = computed(() => !isFolder.value && !!pins.value?.some((note) => note.id === item().id));
  const to = computed(() => `/${isFolder.value ? 'folders' : 'notes'}/${item().id}`);
  useDragItem(link, item);
  // Only folders take drops: a note target always refuses.
  const isOver = useDropFolder(
    computed(() => (isFolder.value ? link.value : null)),
    () => item().id,
  );
  const format = (at?: string) =>
    at ? new Date(at).toLocaleDateString(locale.value, { day: 'numeric', month: 'short', year: 'numeric' }) : '';
  const date = computed(() => format(item().updated_at ?? item().created_at));
  return { isFolder, pinned, to, isOver, format, date };
}
