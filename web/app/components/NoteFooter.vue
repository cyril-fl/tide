<script setup lang="ts">
import type { DropdownMenuItem } from '@nuxt/ui';
import type { Pinned } from '~/types/items';

// The footer of the note editor: its related notes without the context panel, its path, save status and word count, and its actions.
// branchMenu: the history and the branch actions, from useNoteForks, which opens the history through showHistory.
const props = defineProps<{
  noteId?: string;
  path: string;
  status: string;
  failed: boolean;
  words: number;
  readonly: boolean;
  sourceMode: boolean;
  branchMenu: DropdownMenuItem[][];
}>();
defineEmits<{ lock: []; restore: [content: string]; source: [] }>();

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
</script>

<template>
  <footer class="shrink-0 border-t border-default px-8">
    <RelatedNotes v-if="noteId && !panel" :key="noteId" :note-id="noteId" />
    <div class="flex h-9 items-center gap-2 text-xs text-muted">
      <PathNav :path="path" />
      <span class="ml-auto shrink-0" :class="{ 'text-error': failed }" role="status">{{ status }}</span>
      <!-- The word count and the outline belong to the editor: hidden in the source mode. Dropping `!sourceMode` shows the count, which follows the text; the outline would also need its headings read from the text. -->
      <span v-if="has('wordCount') && !sourceMode" class="shrink-0 tabular-nums">{{ $t('note.words', words) }}</span>
      <UTooltip v-if="noteId && has('noteLock')" :text="readonly ? $t('note.unlock') : $t('note.lock')">
        <UButton
          :icon="readonly ? icons.lock : icons.unlock"
          color="neutral"
          variant="ghost"
          size="xs"
          :aria-label="$t('note.lock')"
          :aria-pressed="readonly"
          @click="$emit('lock')"
        />
      </UTooltip>
      <UTooltip v-if="noteId" :text="pinned ? $t('items.unpin') : $t('items.pin')">
        <UButton
          :icon="pinned ? icons.pin : icons.unpin"
          color="neutral"
          variant="ghost"
          size="xs"
          :aria-label="$t('items.pin')"
          :aria-pressed="pinned"
          @click="pinItem({ id: noteId, kind: 'note' }, !pinned)"
        />
      </UTooltip>
      <NoteHistory
        v-if="noteId && has('noteHistory') && !panel"
        ref="history"
        menu
        :note-id="noteId"
        :readonly="readonly"
        @restore="$emit('restore', $event)"
      />
      <UDropdownMenu v-if="noteId" :items="branchMenu" :ui="{ content: 'max-w-72' }">
        <UTooltip :text="$t('fork.menu')">
          <UButton :icon="icons.fork" color="neutral" variant="ghost" size="xs" :aria-label="$t('fork.menu')" />
        </UTooltip>
      </UDropdownMenu>
      <UTooltip
        v-if="has('sourceMode')"
        :text="!sourceMode ? $t('note.source') : $t('note.editor')"
        :kbds="shortcuts.toggleSource"
      >
        <UButton
          :icon="!sourceMode ? icons.source : icons.editor"
          color="neutral"
          variant="ghost"
          size="xs"
          :aria-label="$t('note.source')"
          :aria-pressed="sourceMode"
          @click="$emit('source')"
        />
      </UTooltip>
      <UTooltip
        v-if="has('focusMode')"
        :text="focus ? $t('note.unfocus') : $t('note.focus')"
        :kbds="shortcuts.focusMode"
      >
        <UButton
          :icon="focus ? icons.unfocus : icons.focus"
          color="neutral"
          variant="ghost"
          size="xs"
          :aria-label="focus ? $t('note.unfocus') : $t('note.focus')"
          :aria-pressed="focus"
          class="hidden lg:inline-flex"
          @click="focus = !focus"
        />
      </UTooltip>
    </div>
  </footer>
</template>
