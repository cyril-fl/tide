<script setup lang="ts">
import type { DropdownMenuItem } from '@nuxt/ui';
import { breakpointsTailwind } from '@vueuse/core';
import type { Pinned } from '~/types/items';

// The footer of the note editor, a PageFooter: its related notes without the context panel above, its save status as the tag,
// its word count and actions on the right.
// branchMenu: the history and the branch actions, from useNoteForks, which opens the history through showHistory.
const props = defineProps<{
  noteId?: string;
  path: string;
  /** The save's state, a key of the i18n `note` and of useIcons. */
  status?: 'saved' | 'saving' | 'notSaved' | 'emptyWillTrash';
  words: number;
  readonly: boolean;
  sourceMode: boolean;
  branchMenu: DropdownMenuItem[][];
}>();

const { icons } = useIcons();
const { shortcuts } = useShortcuts();
const { has } = usePlan();
const focus = useState('focus', () => false);
const panel = useContextPanel();
const { pinItem } = useItems();
const pins = useNuxtData<Pinned[]>('pinned').data;
const pinned = computed(() => !!pins.value?.some((note) => note.id === props.noteId));
const history = useTemplateRef<{ show: () => void }>('history');
defineExpose({ showHistory: () => history.value?.show() });

const { t } = useI18n();
const emit = defineEmits<{ lock: []; restore: [content: string]; source: [] }>();
// A save is shown only once it lasts: a quick one would flash the tag; the state before it stays meanwhile.
const longSave = refDebounced(
  computed(() => props.status === 'saving'),
  400,
);
const shown = computed<typeof props.status>((previous) =>
  props.status === 'saving' && !longSave.value ? previous : props.status,
);
const tag = computed(
  () =>
    shown.value && {
      label: t(`note.${shown.value}`),
      icon: icons[shown.value],
      color: shown.value === 'notSaved' ? ('error' as const) : ('neutral' as const),
    },
);
const wide = useBreakpoints(breakpointsTailwind).greaterOrEqual('lg');
// The word count and the buttons, in the order they show; those the width does not hold go, from the end, into ⋯.
// tooltip, the action's name in the ⋯ menu; label, the button's aria-label (and the word count's text).
type Action = {
  key: string;
  label: string;
  tooltip?: string;
  icon?: string;
  pressed?: boolean;
  kbds?: string[];
  onSelect?: () => void;
  children?: DropdownMenuItem[][];
};
const actions = computed((): Action[] => [
  // The word count and the outline belong to the editor: hidden in the source mode. Dropping `!sourceMode` shows the count, which follows the text; the outline would also need its headings read from the text.
  ...(has('wordCount') && !props.sourceMode ? [{ key: 'words', label: t('note.words', props.words) }] : []),
  ...(props.noteId && has('noteLock')
    ? [
        {
          key: 'lock',
          label: t('note.lock'),
          tooltip: props.readonly ? t('note.unlock') : t('note.lock'),
          icon: props.readonly ? icons.lock : icons.unlock,
          pressed: props.readonly,
          onSelect: () => emit('lock'),
        },
      ]
    : []),
  ...(props.noteId
    ? [
        {
          key: 'pin',
          label: t('items.pin'),
          tooltip: pinned.value ? t('items.unpin') : t('items.pin'),
          icon: pinned.value ? icons.pin : icons.unpin,
          pressed: pinned.value,
          onSelect: () => pinItem({ id: props.noteId!, kind: 'note' }, !pinned.value),
        },
        {
          key: 'fork',
          label: t('fork.menu'),
          tooltip: t('fork.menu'),
          icon: icons.fork,
          children: props.branchMenu,
        },
      ]
    : []),
  ...(has('sourceMode')
    ? [
        {
          key: 'source',
          label: t('note.source'),
          tooltip: !props.sourceMode ? t('note.source') : t('note.editor'),
          icon: !props.sourceMode ? icons.source : icons.editor,
          pressed: props.sourceMode,
          kbds: shortcuts.toggleSource,
          onSelect: () => emit('source'),
        },
      ]
    : []),
  // No focus mode below lg: the layout has nothing to hide there.
  ...(has('focusMode') && wide.value
    ? [
        {
          key: 'focus',
          label: focus.value ? t('note.unfocus') : t('note.focus'),
          tooltip: focus.value ? t('note.unfocus') : t('note.focus'),
          icon: focus.value ? icons.unfocus : icons.focus,
          pressed: focus.value,
          kbds: shortcuts.focusMode,
          onSelect: () => (focus.value = !focus.value),
        },
      ]
    : []),
]);
// The ⋯ button, xs, and the gap before it.
const fit = useOverflowFit(
  useTemplateRef('actionsBox'),
  useTemplateRef('measure'),
  '[data-fit]',
  () => actions.value.length,
  32,
);
const more = computed((): DropdownMenuItem[][] => {
  const hidden = actions.value.slice(fit.value);
  return [
    hidden.filter((action) => !action.icon).map((action) => ({ type: 'label' as const, label: action.label })),
    hidden
      .filter((action) => action.icon)
      .map((action) => ({
        label: action.tooltip,
        icon: action.icon,
        kbds: action.kbds,
        children: action.children,
        onSelect: action.onSelect,
      })),
  ].filter((group) => group.length);
});
</script>

<template>
  <PageFooter :path="path" :status="tag">
    <template #above>
      <RelatedNotes v-if="noteId && !panel" :key="noteId" :note-id="noteId" />
    </template>
    <div ref="actionsBox" class="relative flex min-w-0 flex-1 items-center justify-end gap-2 overflow-hidden">
      <template v-for="action in actions.slice(0, fit)" :key="action.key">
        <span v-if="!action.icon" class="shrink-0 tabular-nums">{{ action.label }}</span>
        <UDropdownMenu v-else-if="action.children" :items="action.children" :ui="{ content: 'max-w-72' }">
          <UTooltip :text="action.tooltip">
            <UButton :icon="action.icon" color="neutral" variant="ghost" size="xs" :aria-label="action.label" />
          </UTooltip>
        </UDropdownMenu>
        <UTooltip v-else :text="action.tooltip" :kbds="action.kbds">
          <UButton
            :icon="action.icon"
            color="neutral"
            variant="ghost"
            size="xs"
            :aria-label="action.label"
            :aria-pressed="action.pressed"
            @click="action.onSelect?.()"
          />
        </UTooltip>
      </template>
      <UDropdownMenu
        v-if="fit < actions.length"
        :items="more"
        :content="{ align: 'end' }"
        :ui="{ content: 'max-w-72' }"
      >
        <UTooltip :text="$t('note.moreTools')">
          <UButton :icon="icons.more" color="neutral" variant="ghost" size="xs" :aria-label="$t('note.moreTools')" />
        </UTooltip>
      </UDropdownMenu>
      <!-- The full row, unseen, gives where each item ends. -->
      <div
        ref="measure"
        class="pointer-events-none invisible absolute top-0 left-0 flex w-max items-center gap-2"
        inert
        aria-hidden="true"
      >
        <template v-for="action in actions" :key="action.key">
          <span v-if="!action.icon" data-fit class="shrink-0 tabular-nums">{{ action.label }}</span>
          <UButton v-else data-fit :icon="action.icon" color="neutral" variant="ghost" size="xs" />
        </template>
      </div>
    </div>
    <NoteHistory
      v-if="noteId && has('noteHistory') && !panel"
      ref="history"
      menu
      :note-id="noteId"
      :readonly="readonly"
      @restore="$emit('restore', $event)"
    />
  </PageFooter>
</template>
