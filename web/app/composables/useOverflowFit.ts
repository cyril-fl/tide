/**
 * How many of the items matching selector in measure, a hidden copy laid out at full width, fit in box beside a ⋯
 * button of more px. Every item until measured.
 */
export function useOverflowFit(
  box: Readonly<ShallowRef<HTMLElement | null>>,
  measure: Readonly<ShallowRef<HTMLElement | null>>,
  selector: string,
  count: () => number,
  more?: number,
) {
  const { width } = useElementSize(box);
  const ends = ref<number[]>([]);
  useResizeObserver(measure, () => {
    ends.value = [...(measure.value?.querySelectorAll<HTMLElement>(selector) ?? [])].map(
      (item) => item.offsetLeft + item.offsetWidth,
    );
  });
  return computed(() => (ends.value.length ? Math.min(fitGroups(ends.value, width.value, more), count()) : count()));
}
