import type { ContextMenuItem } from '@nuxt/ui';

/** The changes to a tag, which rewrite its notes (the views and the preview read again afterwards), and its context menu. */
export function useTagChanges() {
  const api = useApi();
  const route = useRoute();
  const nuxtApp = useNuxtApp();
  const { prompt, confirm } = useDialogs();
  const { t } = useI18n();
  const { icons } = useIcons();
  const { copy } = useItemCopy();

  async function renameTag(value: string) {
    const next = await prompt({ title: t('items.renameTag'), value, action: t('common.rename') });
    if (!next || next === value) return;
    await changeTag(value, { method: 'PATCH', body: { value: next }, conflict: t('items.tagTaken') }, tagPath(next));
  }

  /** Asks first: the tag is also erased from the text of its notes, and no trash keeps it. */
  async function removeTag(value: string) {
    const confirmed = await confirm({
      title: t('items.deleteTag', { value }),
      description: t('items.deleteTagDescription'),
      action: t('common.delete'),
    });
    if (confirmed) await changeTag(value, { method: 'DELETE' }, '/');
  }

  /** On the tag's page, leaves it for next before reading again: the old page would only find the tag gone. */
  async function changeTag(value: string, options: Parameters<typeof api>[1], next: string) {
    try {
      await api(`/api${tagPath(value)}`, options);
    } catch {
      return; // The toast already told the user.
    }
    if (route.path === tagPath(value)) await navigateTo(next, { replace: true });
    await nuxtApp.callHook('note:changed'); // The text of its notes changed: the preview reads it again too.
  }

  function tagMenu(value: string): ContextMenuItem[][] {
    return [
      [
        { label: t('common.rename'), icon: icons.rename, onSelect: () => renameTag(value) },
        { label: t('items.copyName'), icon: icons.copy, onSelect: () => copy(`#${value}`) },
      ],
      [{ label: t('common.delete'), icon: icons.delete, color: 'error' as const, onSelect: () => removeTag(value) }],
    ];
  }

  return { renameTag, removeTag, tagMenu };
}
