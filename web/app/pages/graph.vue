<script setup lang="ts">
import type { NotesGraph } from '~/types/items';

definePageMeta({ feature: 'graph' });

const { icons } = useIcons();
const appConfig = useAppConfig();

const route = useRoute();
const api = useApi();

// From a note: its neighborhood, as the mini graph of its panel. Otherwise every note. Both laid out by the server.
const noteId = computed(() => (typeof route.query.note === 'string' ? route.query.note : undefined));
const { data: near } = useNoteGraph(noteId);
const { data: all } = useLazyAsyncData(
  'graph',
  () => (noteId.value ? Promise.resolve(null) : api<NotesGraph>('/api/graph/notes', { timeout: API_SLOW })),
  { watch: [noteId] },
);
const graph = computed(() => (noteId.value ? near.value : all.value));
// The neighborhood starts with its note.
const center = computed(() => (noteId.value ? near.value?.notes[0] : undefined));

const selectedNotePath = computed(() => {
  const path = center.value?.path;
  return path?.slice(0, path.lastIndexOf('/')) || '/';
});
</script>

<template>
  <AppPage
    :title="$t('common.graph')"
    :headline="center ? displayTitle(center.title, $t('untitled')) : undefined"
    :path="noteId ? selectedNotePath : undefined"
  >
    <template #actions>
      <UButton
        v-if="noteId"
        :label="$t('graph.showAll')"
        :icon="icons.graph"
        to="/graph"
        color="neutral"
        variant="ghost"
        size="sm"
      />
    </template>
    <div class="flex flex-1 flex-col p-4 sm:p-8">
      <template v-if="graph">
        <GraphView v-if="graph.notes.length" class="min-h-0 flex-1" :graph="graph" :selected="noteId" />
        <UEmpty
          v-else
          :icon="icons.graph"
          :title="$t('graph.empty')"
          :description="$t('graph.emptyDescription')"
          :actions="[{ label: $t('common.newNote'), icon: icons.noteAdd, to: newNotePath() }]"
        />
      </template>
      <!-- The first layout of a big account takes the server a few seconds. -->
      <div v-else class="flex flex-1 items-center justify-center" role="status">
        <UIcon
          :name="appConfig.ui.icons.loading"
          class="size-5 animate-spin text-muted"
          :aria-label="$t('graph.loading')"
        />
      </div>
    </div>
  </AppPage>
</template>
