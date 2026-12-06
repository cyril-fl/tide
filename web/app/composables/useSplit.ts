/** The Ultra panels of the editor side by side (#253): how many the screen holds, and opening a note at an edge. */
export function useSplit() {
  const { has } = usePlan();
  const { icons } = useIcons();
  const { t } = useI18n();
  const tabs = useTabs();
  const route = useRoute();
  const focus = useState('focus', () => false);
  const sidebarOpen = useState('sidebar-open', () => false);
  const headingBeside = useState<{ id: string; heading: string } | null>('headingBeside', () => null);
  const can = computed(() => has('splitView') && !(focus.value && has('focusMode')));
  // Two stacked on a phone or a tablet held upright, then one more panel per wider screen.
  const breakpoints = useBreakpoints({ wide: 1700, wider: 2500 });
  const fits = computed(() =>
    breakpoints.greaterOrEqual('wider').value ? 4 : breakpoints.greaterOrEqual('wide').value ? 3 : 2,
  );
  const max = computed(() => (can.value ? fits.value : 1));
  // On a phone the panels stack (the note page): top and bottom instead of left and right.
  const stacked = usePhone();
  // The panels drawn: the current one alone without the plan or in the focus mode, the others kept for later.
  const panels = computed(() => (can.value ? tabs.layout.value.panels : [tabs.current.value]));
  const shown = computed(() => panels.value.length > 1 && route.path.startsWith('/notes/'));
  const isShown = (id: string) => panels.value.some((panel) => panel.active === id);

  function focusShown(id: string) {
    const open = document.querySelector<HTMLElement>(`[data-note-id="${id}"] .ProseMirror`);
    open?.focus();
    return !!open;
  }

  // Left or top (start), right or bottom (end): a new panel at that edge when the screen has room, else the panel there,
  // in a tab of its own. One already on screen only takes the focus: two editors of the same note would refuse each
  // other's saves (#62). The heading of a [[Note#Heading]] goes through headingBeside: the address stays on the current
  // panel's note.
  function openAtEdge(id: string, end: boolean, heading = '') {
    sidebarOpen.value = false;
    if (focusShown(id)) return;
    headingBeside.value = heading ? { id, heading } : null;
    const where = route.path.startsWith('/notes/') && edgeOf(tabs.layout.value, end, max.value);
    if (!where) return navigateTo(`/notes/${id}`);
    return 'panel' in where ? tabs.openIn(where.panel, id, true) : tabs.openAt(where.at, id);
  }

  // ⌘ + click on a link, the search's "Open a note right/below…": the right or bottom edge.
  const openOther = (id: string, heading = '') => openAtEdge(id, true, heading);

  // "Open in the editor": the panel showing the note takes the focus, else the address opens it (useTabs).
  function openInEditor(id: string) {
    const shown = route.path.startsWith('/notes/') && panels.value.find((panel) => panel.active === id);
    if (!shown) return navigateTo(`/notes/${id}`);
    sidebarOpen.value = false;
    tabs.focus(shown.id);
    focusShown(id);
  }

  // A plain click on a link of a panel opens the note there, which becomes the current one; a note shown in another
  // panel takes the focus there instead.
  function openHere(id: string, panelId: string, hash = '') {
    const shown = panels.value.find((panel) => panel.active === id);
    if (shown) return tabs.focus(shown.id);
    tabs.focus(panelId, false);
    return navigateTo(`/notes/${id}${hash}`);
  }

  const edges = (id: string) =>
    stacked.value
      ? [
          { label: t('note.openTop'), icon: icons.openTop, onSelect: () => openAtEdge(id, false) },
          { label: t('note.openBottom'), icon: icons.openBottom, onSelect: () => openAtEdge(id, true) },
        ]
      : [
          { label: t('note.openLeft'), icon: icons.openLeft, onSelect: () => openAtEdge(id, false) },
          { label: t('note.openRight'), icon: icons.openRight, onSelect: () => openAtEdge(id, true) },
        ];

  // What right-clicking a note offers wherever it is listed (tabs, sidebar, folders, links). No note open, or this one on
  // screen (alone, at an edge): open it in the editor. Other notes open: at an edge, left/right or top/bottom when
  // stacked. And a tab of its own in the panel it was asked from when it has none there.
  function openMenu(id: string, from?: string) {
    const others =
      route.path.startsWith('/notes/') && panels.value.some((panel) => panel.active && panel.active !== id);
    const open =
      !others || isShown(id)
        ? [{ label: t('note.openInEditor'), icon: icons.note, onSelect: () => openInEditor(id) }]
        : can.value && max.value > 1
          ? edges(id)
          : [];
    const panel = tabs.layout.value.panels.find((other) => other.id === from) ?? tabs.current.value;
    const tab =
      has('tabs') && !panel.tabs.some((tab) => tab.id === id)
        ? [
            {
              label: t('note.openInTab'),
              icon: icons.newTab,
              onSelect: () =>
                panel.id === tabs.current.value.id ? tabs.openInTab(id) : tabs.openIn(panel.id, id, true),
            },
          ]
        : [];
    return [[...open, ...tab]].filter((group) => group.length);
  }

  // ⌘ + click on a link to a note (tab, sidebar) opens it right or below, not in a new tab of the browser. Not in the
  // lists, where ⌘ + click selects.
  function besideClick(id: string) {
    return (event: MouseEvent) => {
      if (!can.value || max.value < 2 || isShown(id) || !(event.metaKey || event.ctrlKey)) return;
      event.preventDefault();
      openOther(id);
    };
  }

  return { can, fits, max, panels, shown, stacked, headingBeside, openOther, openHere, openMenu, besideClick };
}
