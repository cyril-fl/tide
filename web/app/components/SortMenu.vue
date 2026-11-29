<script setup lang="ts">
import type { ButtonProps, DropdownMenuItem } from '@nuxt/ui';

const { icons } = useIcons();
const { t } = useI18n();

// The sort is a list of keys (see cycleSort), the first deciding first, "-" before one to reverse; "" is neutral (pinned first, then by name).
// Without a v-model, the folders' sort of the account; with one, a list of its own (choices, the keys it offers).
// filters: a group of choices above the sort (what the list shows), filtered when one is on.
type SortKey = 'title' | 'created' | 'updated' | 'pinned';
const props = withDefaults(
  defineProps<{
    modelValue?: string;
    choices?: readonly SortKey[];
    filters?: DropdownMenuItem[];
    filtered?: boolean;
    size?: ButtonProps['size'];
  }>(),
  {
    modelValue: undefined,
    choices: () => ['title', 'created', 'updated', 'pinned'],
    filters: undefined,
    size: undefined,
  },
);
const emit = defineEmits<{ 'update:modelValue': [sort: string] }>();
const folders = useSort();
const sort = computed({
  get: () => props.modelValue ?? folders.value,
  set: (next) => (props.modelValue === undefined ? (folders.value = next) : emit('update:modelValue', next)),
});
const keys = computed(() => (sort.value ? sort.value.split(',') : []));

function label(key: SortKey, reversed: boolean | undefined) {
  if (key === 'pinned' && reversed !== undefined)
    return t(reversed ? 'folder.sortPinnedLast' : 'folder.sortPinnedFirst');
  return t(`folder.sort${key[0]!.toUpperCase()}${key.slice(1)}`);
}

const menu = computed<DropdownMenuItem[][]>(() => [
  ...(props.filters ? [[{ type: 'label' as const, label: t('folder.show') }, ...props.filters]] : []),
  [
    { type: 'label', label: t('folder.sort') },
    ...props.choices.map((key) => {
      const index = keys.value.findIndex((k) => k.replace(/^-/, '') === key);
      const reversed = index < 0 ? undefined : keys.value[index]!.startsWith('-');
      return {
        label: label(key, reversed),
        icon: reversed ? icons.descending : icons.ascending,
        color: reversed !== undefined ? ('primary' as const) : undefined,
        // The icon of an idle choice keeps its room: the labels stay aligned.
        ui: { itemLeadingIcon: reversed !== undefined ? 'text-primary' : 'invisible' },
        // Its rank when several choices are on: the first decides first.
        kbds: index >= 0 && keys.value.length > 1 ? [String(index + 1)] : undefined,
        onSelect: (event: Event) => {
          event.preventDefault(); // The menu stays open for the next click.
          sort.value = cycleSort(sort.value, key);
        },
      };
    }),
  ],
  [
    {
      label: t('folder.sortReset'),
      icon: icons.close,
      disabled: !sort.value,
      onSelect: () => (sort.value = ''),
    },
  ],
]);
</script>

<template>
  <UDropdownMenu :items="menu" :content="{ align: 'end' }">
    <UTooltip :text="$t('folder.sort')">
      <UButton
        :icon="icons.sort"
        :color="sort || filtered ? 'primary' : 'neutral'"
        variant="ghost"
        :size="size"
        :aria-label="$t('folder.sort')"
      />
    </UTooltip>
  </UDropdownMenu>
</template>
