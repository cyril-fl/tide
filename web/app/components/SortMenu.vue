<script setup lang="ts">
import type { ButtonProps, DropdownMenuItem } from '@nuxt/ui';
import type { Item } from '~/types/items';

const { icons } = useIcons();
const { t } = useI18n();

// The sort is a list of keys (see cycleSort), the first deciding first, "-" before one to reverse; "" is neutral (pinned
// first, then by name). A click on a choice goes ascending, descending, then off.
// Without a v-model, the folders' sort of the account; with one, a list of its own (choices, the keys it offers).
// typed: a Type row too, all, notes or folders only (v-model:kind), a click going to the next.
type SortKey = 'title' | 'created' | 'updated' | 'pinned';
const props = withDefaults(
  defineProps<{
    modelValue?: string;
    choices?: readonly SortKey[];
    typed?: boolean;
    size?: ButtonProps['size'];
    icon?: string;
  }>(),
  { modelValue: undefined, choices: () => ['title', 'created', 'updated', 'pinned'], size: undefined, icon: undefined },
);
const emit = defineEmits<{ 'update:modelValue': [sort: string] }>();
const kind = defineModel<Item['kind']>('kind');
const folders = useSort();
const sort = computed({
  get: () => props.modelValue ?? folders.value,
  set: (next) => (props.modelValue === undefined ? (folders.value = next) : emit('update:modelValue', next)),
});
const keys = computed(() => (sort.value ? sort.value.split(',') : []));

function label(key: SortKey, reversed: boolean | undefined) {
  if (key === 'pinned' && reversed !== undefined) return t(reversed ? 'folder.by.pinnedLast' : 'folder.by.pinnedFirst');
  return t(`folder.by.${key}`);
}

const kinds = [undefined, 'note', 'folder'] as const;
// reversed and rank: what the trailing slot of a sort shows.
type SortItem = DropdownMenuItem & { reversed?: boolean; rank?: string };
const menu = computed<SortItem[][]>(() => [
  [
    { type: 'label', label: t('folder.sort') },
    ...props.choices.map((key) => {
      const index = keys.value.findIndex((k) => k.replace(/^-/, '') === key);
      const reversed = index < 0 ? undefined : keys.value[index]!.startsWith('-');
      return {
        label: label(key, reversed),
        // On the right, the way of a choice on, and its rank when several are: the first decides first.
        slot: 'sort' as const,
        reversed,
        rank: index >= 0 && keys.value.length > 1 ? String(index + 1) : undefined,
        onSelect: (event: Event) => {
          event.preventDefault(); // The menu stays open for the next click.
          sort.value = cycleSort(sort.value, key);
        },
      };
    }),
    ...(props.typed
      ? [
          {
            label: t('folder.type'),
            slot: 'type' as const,
            onSelect: (event: Event) => {
              event.preventDefault(); // The menu stays open: the row shows the next type.
              kind.value = kinds[(kinds.indexOf(kind.value) + 1) % kinds.length];
            },
          },
        ]
      : []),
  ],
  [
    {
      label: t('folder.reset'),
      icon: icons.reset,
      disabled: !sort.value && !kind.value, // Kept, disabled: the menu keeps its size.
      onSelect: () => ((sort.value = ''), (kind.value = undefined)),
    },
  ],
]);
</script>

<template>
  <UDropdownMenu :items="menu" :content="{ align: 'end' }" :ui="{ content: 'min-w-60' }">
    <UTooltip :text="$t('folder.sort')">
      <UButton
        :icon="icon ?? icons.sort"
        :color="sort || kind ? 'primary' : 'neutral'"
        variant="ghost"
        :size="size"
        :aria-label="$t('folder.sort')"
      />
    </UTooltip>
    <template #sort-trailing="{ item }: { item: SortItem }">
      <!-- A fixed box, the arrow hidden on an idle choice: every row keeps the same size. -->
      <span class="flex size-5 items-center justify-center" :class="item.reversed === undefined && 'invisible'">
        <UChip :text="item.rank" :show="!!item.rank" size="xl">
          <UIcon :name="item.reversed ? icons.descending : icons.ascending" class="size-4 text-muted" />
        </UChip>
      </span>
    </template>
    <template #type-trailing>
      <span class="text-muted">{{ $t(kind ? `folder.only.${kind}` : 'folder.only.all') }}</span>
    </template>
  </UDropdownMenu>
</template>
