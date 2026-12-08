import type { CommandPaletteItem } from '@nuxt/ui';
import type { Ref } from 'vue';
import type { TagFilter } from '~/utils/tagFilter';

/**
 * The tags of the palette: after a #, a list of the tags starting with what follows it (-# to exclude); picked, a tag
 * leaves the text for a chip of the field, the sidebar's, that a click includes, excludes, then leaves.
 */
export function usePaletteTags(term: Ref<string>, open: Ref<boolean>) {
  const { icons } = useIcons();
  const { t } = useI18n();
  const { data: tags } = useTags();

  const chips = ref<TagFilter>({ and: [], not: [] });
  watch(open, (isOpen) => isOpen || (chips.value = { and: [], not: [] }));
  const chipCount = computed(() => chips.value.and.length + chips.value.not.length);

  // The tag still typed searches nothing: it is a pick in the making.
  const text = (search: string) => (typedTag(search)?.rest ?? search).trim();
  const searching = computed(() => !!text(term.value) || chipCount.value > 0);
  // The chips as the search's query: the API names the tags by id.
  const tagQuery = () => {
    const ids = (values: string[]) =>
      values.flatMap((value) => tags.value.find((tag) => tag.value === value)?.id ?? []);
    return { tags_all: ids(chips.value.and), tags_none: ids(chips.value.not) };
  };

  const tagItems = computed<CommandPaletteItem[]>(() => {
    const tag = typedTag(term.value);
    if (!tag) return [];
    const { and, not } = chips.value;
    return tags.value
      .map(({ value }) => value)
      .filter((value) => !and.includes(value) && !not.includes(value))
      .filter((value) => value.toLowerCase().startsWith(tag.prefix.toLowerCase()))
      .map((value) => ({
        label: `#${value}`,
        icon: icons.tag,
        onSelect: (event: Event) => {
          event.preventDefault();
          chips.value = tag.exclude ? { and, not: [...not, value] } : { and: [...and, value], not };
          term.value = tag.rest && `${tag.rest} `;
        },
      }));
  });
  const cycleTag = (value: string) => (chips.value = nextTagFilter(chips.value, value));

  // The field of the palette, where the chips go: its UInput gives no slot before the text. Looked up once a chip
  // exists, the palette being open by then.
  const field = computed(() =>
    open.value && chipCount.value
      ? (document.querySelector<HTMLElement>('[role="dialog"] [data-slot="input"]') ?? undefined)
      : undefined,
  );
  // Backspace in an empty field takes the last chip away.
  useEventListener(
    field,
    'keydown',
    (event: KeyboardEvent) => {
      const { and, not } = chips.value;
      if (event.key !== 'Backspace' || term.value || !chipCount.value) return;
      event.preventDefault();
      chips.value = not.length ? { and, not: not.slice(0, -1) } : { and: and.slice(0, -1), not };
    },
    { capture: true },
  );

  // Chips alone: an action opens their tags' page, with the same filter.
  const goToTags = computed<CommandPaletteItem[]>(() => {
    const { and, not } = chips.value;
    if (text(term.value) || !chipCount.value) return [];
    const label = [...and.map((tag) => `#${tag}`), ...not.map((tag) => `−#${tag}`)].join(' ');
    return [{ label: t('search.goToTags', { tags: label }), icon: icons.tag, to: tagFilterPath(chips.value) }];
  });

  return { chips, tagItems, goToTags, field, searching, text, tagQuery, cycleTag };
}
