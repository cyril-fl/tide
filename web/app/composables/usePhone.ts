import type { MaybeComputedElementRef } from '@vueuse/core';

/** A phone: the splits stack (the list and its preview, the editor's panels) and the toolbar's groups fold. */
export const usePhone = () => useMediaQuery('(max-width: 639px)');

/**
 * A stacked panel's minimum as the splitter's % of its height: `px` keeps its bars whole (tabs, toolbar, footer), else
 * the footer climbs over the toolbar. Never above half, two panels must fit.
 */
export function useStackedMin(splitter: MaybeComputedElementRef) {
  const { height } = useElementSize(splitter);
  return (px: number, percent: number) =>
    height.value ? Math.min(50, Math.max(percent, (px / height.value) * 100)) : percent;
}
