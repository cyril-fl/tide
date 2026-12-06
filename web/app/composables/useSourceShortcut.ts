/**
 * Cmd+Shift+E switches the note editor (its root element, the article) to the source mode and back, even while typing (Cmd+E is TipTap's inline code).
 * The editor holding the focus switches, else the panel the address shows (current).
 */
export function useSourceShortcut(current: () => boolean | undefined, toggle: () => void) {
  const root = useCurrentElement();
  const { has } = usePlan();
  const { key } = useShortcuts();
  defineShortcuts({
    [key('toggleSource')]: {
      usingInput: true,
      handler: () => {
        if (!has('sourceMode')) return;
        const focused = document.activeElement?.closest('article[data-note-id]');
        if (focused ? focused === root.value : current()) toggle();
      },
    },
  });
}
