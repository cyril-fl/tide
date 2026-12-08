import type { DropdownMenuItem, EditorToolbarItem } from '@nuxt/ui';

/**
 * As on GitHub, the toolbar keeps the groups its width holds and the others go, whole, into a ⋯ menu at its end.
 * measure holds a hidden copy of the full toolbar, which gives where each group ends. The table grid has no menu item
 * of its own: tableOpen opens it from the menu.
 */
export function useToolbarOverflow(
  toolbar: Ref<EditorToolbarItem[][]>,
  box: Readonly<ShallowRef<HTMLElement | null>>,
  measure: Readonly<ShallowRef<HTMLElement | null>>,
) {
  const { icons } = useIcons();
  const { t } = useI18n();
  const { width } = useElementSize(box);
  const ends = ref<number[]>([]);
  useResizeObserver(measure, () => {
    ends.value = [...(measure.value?.querySelectorAll<HTMLElement>('[data-slot=group]') ?? [])].map(
      (group) => group.offsetLeft + group.offsetWidth,
    );
  });
  // Until measured, every group: the toolbar clips them.
  const fit = computed(() =>
    ends.value.length ? Math.min(fitGroups(ends.value, width.value), toolbar.value.length) : toolbar.value.length,
  );
  const tableOpen = ref(false);

  function menuItem(item: EditorToolbarItem): DropdownMenuItem {
    const label = item.tooltip?.text ?? (item as { 'aria-label'?: string })['aria-label'];
    if (item.slot === 'table')
      return { label: t('note.table'), icon: icons.table, onSelect: () => (tableOpen.value = true) };
    // A group a phone folded into a menu: a submenu.
    if ('items' in item && item.items) return { label, icon: item.icon, children: item.items as DropdownMenuItem[] };
    return { ...item, label, onSelect: 'onClick' in item ? (item.onClick as DropdownMenuItem['onSelect']) : undefined };
  }

  const shownToolbar = computed((): EditorToolbarItem[][] =>
    fit.value < toolbar.value.length
      ? [
          ...toolbar.value.slice(0, fit.value),
          [
            {
              icon: icons.more,
              tooltip: { text: t('note.moreTools') },
              'aria-label': t('note.moreTools'),
              content: { align: 'end' },
              items: toolbar.value.slice(fit.value).map((group) => group.map(menuItem)),
            },
          ],
        ]
      : toolbar.value,
  );
  return { shownToolbar, fit, tableOpen };
}
