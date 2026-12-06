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
 * The selection mode of a touch screen (#245): every row shows a circle, a tap checks it instead of opening it, a drag
 * from the circles draws the lasso. Entered by a long hold on a row or from its menu, left by Done or a page change.
 */
export const useSelecting = createGlobalState(() => {
  const on = ref(false);
  const route = useRoute();
  watch(
    () => route.fullPath,
    () => (on.value = false),
  );
  return on;
});
