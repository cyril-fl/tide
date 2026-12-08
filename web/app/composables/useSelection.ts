/** The items selected with ⌘ or ⇧ in the folder shown: emptied when the page changes. */
export const useSelection = createGlobalState(() => {
  const ids = ref<string[]>([]);
  const route = useRoute();
  watch(
    () => route.fullPath,
    () => (ids.value = []),
  );
  return ids;
});

/**
 * The selection mode, on while an item is selected, however it was (⌘ or ⇧-click, the lasso, a finger held on a row,
 * #245): every row shows a checkbox, a click or a tap checks it instead of opening it, the page's bar gives the count,
 * the actions on the selection and Done. Left by Done, Escape, the last item unchecked or a page change.
 */
export function useSelecting() {
  const selection = useSelection();
  return computed(() => selection.value.length > 0);
}
