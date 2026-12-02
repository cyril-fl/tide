import type { ContextMenuItem } from '@nuxt/ui';
import type { FolderPath, Item, ItemDetail } from '~/types/items';
import type { MenuItem } from './useItems';

/** Hands an item out, to an agent or another note: its link, id, path or title copied, its text shared. */
export function useItemCopy() {
  const api = useApi();
  const { icons } = useIcons();
  const { t } = useI18n();
  const toast = useToast();

  /** Hands the note's markdown to the system's share sheet, or to the clipboard where there is none. */
  async function shareItem(item: Pick<Item, 'id' | 'title'>) {
    const note = await api<ItemDetail>(`/api/notes/${item.id}`).catch(() => undefined);
    if (!note) return; // The toast already told the user.
    const title = displayTitle(item.title, t('untitled'));
    const text = note.content ?? '';
    if (navigator.share) {
      // Cancelling the sheet rejects: nothing to say.
      await navigator.share({ title, text }).catch(() => undefined);
      return;
    }
    try {
      await navigator.clipboard.writeText(text);
      toast.add({ title: t('items.copied'), color: 'success' });
    } catch {
      // No clipboard either: the page is not a secure context (plain http).
      toast.add({ title: t('items.shareFailed'), color: 'error' });
    }
  }

  /** Copies text, or what the promise gives: a ClipboardItem keeps the click's permission while it waits (Safari). */
  async function copy(text: string | Promise<string>) {
    try {
      if (typeof text === 'string') await navigator.clipboard.writeText(text);
      else {
        const blob = text.then((value) => new Blob([value], { type: 'text/plain' }));
        await navigator.clipboard.write([new ClipboardItem({ 'text/plain': blob })]);
      }
      toast.add({ title: t('items.copiedText'), color: 'success' });
    } catch {
      // Not a secure context (plain http), or the path could not be read.
      toast.add({ title: t('items.copyFailed'), color: 'error' });
    }
  }

  /** The folder the item is in, null at the root, read from the API: the sidebar and the tabs do not know it. */
  async function parentOf(item: Pick<Item, 'id' | 'kind'>) {
    const read = await api<ItemDetail>(`/api/${item.kind}s/${item.id}`);
    return read.item.parent_id ?? null;
  }

  /** The item's path from the root, /Folder/Note, the way the MCP and the CLI name it. */
  // eslint-disable-next-line @typescript-eslint/no-unused-vars -- kept for the hidden Path entry of copyMenu
  async function pathOf(item: MenuItem) {
    if (item.path) return item.path;
    const folders = useNuxtData<FolderPath[]>('folder-paths').data.value ?? (await api<FolderPath[]>('/api/folders'));
    const at = (id: string | null) => (id ? (folders.find((folder) => folder.id === id)?.path ?? '') : '');
    if (item.kind === 'folder') return at(item.id);
    return `${at(item.parent_id ?? (await parentOf(item)))}/${item.title}`;
  }

  /** The Copy submenu, to hand an item to an agent or another note. */
  function copyMenu(item: MenuItem): ContextMenuItem {
    const title = displayTitle(item.title, t('untitled'));
    const note = item.kind === 'note';
    return {
      label: t('items.copy'),
      icon: icons.copy,
      children: [
        { label: t('items.copyLink'), onSelect: () => copy(`${location.origin}/${item.kind}s/${item.id}`) },
        { label: t('items.copyId'), onSelect: () => copy(item.id) },
        // Hidden: the user found the path and the wiki link useless in the menu. Uncomment to bring them back.
        // { label: t('items.copyPath'), onSelect: () => copy(pathOf(item)) },
        { label: t(note ? 'items.copyTitle' : 'items.copyName'), onSelect: () => copy(title) },
        // ...(note ? [{ label: t('items.copyWikiLink'), onSelect: () => copy(`[[${title}]]`) }] : []),
      ],
    };
  }

  return { shareItem, copy, parentOf, copyMenu };
}
