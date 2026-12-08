<script setup lang="ts">
import type { NotesGraph } from '~/types/items';

// The context panel of a note (Pro), drawn by the layout beside it: its outline, related notes, history and mini graph.
// outline: the headings of the note, hidden in the source mode; a click asks the editor to scroll to one.
const props = defineProps<{
  noteId?: string;
  readonly: boolean;
  savedAt?: string;
  outline: { level: number; text: string; pos: number }[];
  sourceMode: boolean;
}>();
defineEmits<{ restore: [content: string]; scroll: [pos: number] }>();

const { has } = usePlan();
// Laid out by the server, only when the panel shows it.
const { data: graph, status: graphStatus } = useNoteGraph(() => (has('graph') ? props.noteId : undefined));
// The graph of the previous note until this one's comes, rather than none (#154).
const lastGraph = useState<NotesGraph | null | undefined>('graph-shown');
watch(graph, (value) => value && (lastGraph.value = value), { immediate: true });
const nearGraph = computed(() => graph.value ?? (graphStatus.value === 'error' ? undefined : lastGraph.value));
</script>

<template>
  <nav v-if="!sourceMode" :aria-label="$t('note.outline')">
    <h2 class="mb-2 text-xs font-medium text-muted">{{ $t('note.outline') }}</h2>
    <p v-if="!outline.length" class="text-xs text-dimmed">{{ $t('note.noOutline') }}</p>
    <UButton
      v-for="heading in outline"
      :key="heading.pos"
      :label="heading.text"
      color="neutral"
      variant="link"
      block
      class="justify-start py-1 pr-0 text-sm"
      :style="{ paddingLeft: `${(heading.level - 1) * 0.75}rem` }"
      @click="$emit('scroll', heading.pos)"
    />
  </nav>
  <RelatedNotes v-if="noteId" :key="noteId" :note-id="noteId" panel />
  <NoteHistory
    v-if="noteId && has('noteHistory')"
    :key="noteId"
    :note-id="noteId"
    :readonly="readonly"
    :saved-at="savedAt"
    panel
    @restore="$emit('restore', $event)"
  />
  <!-- At the bottom of the panel, kept in sight while the rest scrolls. -->
  <section
    v-if="has('graph') && nearGraph && nearGraph.notes.length > 1"
    class="sticky bottom-0 mt-auto -mb-4 bg-default pb-4"
  >
    <div class="mb-2 flex items-center justify-between">
      <h2 class="text-xs font-medium text-muted">{{ $t('common.graph') }}</h2>
    </div>
    <GraphView :graph="nearGraph" :selected="noteId" mini class="h-56!" />
  </section>
</template>
