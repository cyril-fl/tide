<script setup lang="ts">
import type { ItemDetail, NoteRef, Skill, Snippet } from '~/types/items';

// A skill is a snippet with a description, and a name in the Agent Skills format.
const props = defineProps<{ title: string; value?: Snippet | Skill; skill?: boolean }>();
const emit = defineEmits<{ close: [value?: Snippet | Skill] }>();

const { icons } = useIcons();
const { has } = usePlan();
const api = useApi();

const name = ref(props.value?.name ?? '');
const content = ref(props.value?.content ?? '');
const description = ref(props.value && 'description' in props.value ? props.value.description : '');
// Shown once typed: an empty name only disables the save. The server checks it again, and the names taken.
const nameError = computed(() => props.skill && !!name.value.trim() && !validSkillName(name.value.trim()));
const ready = computed(() => !!name.value.trim() && !nameError.value && (!props.skill || !!description.value.trim()));
// The editor keeps its own text: handing back what it writes would start it again on every key.
// It only reads start, which the source mode, written as plain text, sets back on its way out.
const source = ref(false);
const start = ref(content.value);
function toggleSource() {
  if (source.value) start.value = content.value;
  source.value = !source.value;
}

// The notes offered to start from, found by the API like the [[links]]: the whole list is too heavy.
const query = ref('');
const search = refDebounced(query, 150);
const { data: notes } = useLazyAsyncData(
  'snippet-notes',
  () => api<NoteRef[]>('/api/notes', { query: { q: search.value }, quiet: true }),
  { watch: [search], default: () => [] as NoteRef[] },
);

// Picked, the note's text replaces the content, without its title: the name holds it when still empty, a snippet's
// only, as a title is seldom a skill's name.
async function fromNote(note?: NoteRef) {
  if (!note) return;
  const detail = await api<ItemDetail>(`/api/notes/${note.id}`);
  content.value = start.value = withoutTitle(detail.content ?? '');
  if (!name.value.trim() && !props.skill) name.value = note.title;
}

function submit() {
  if (!ready.value) return;
  const value = { name: name.value.trim(), content: content.value };
  emit('close', props.skill ? { ...value, description: description.value.trim() } : value);
}
</script>

<template>
  <UModal :title="title" :close="false" :ui="{ content: 'max-w-2xl' }" @update:open="emit('close')">
    <template #body>
      <form id="snippet" class="flex flex-col gap-4" @submit.prevent="submit">
        <UFormField
          :help="skill ? $t('settings.skillNameHelp') : undefined"
          :error="nameError ? $t('settings.skillNameHelp') : undefined"
        >
          <UInput
            v-model="name"
            autofocus
            class="w-full"
            :maxlength="skill ? maxSkillName : undefined"
            :placeholder="skill ? $t('settings.skillNamePlaceholder') : $t('settings.snippetName')"
            :aria-label="$t('settings.snippetName')"
          />
        </UFormField>
        <UFormField v-if="skill">
          <UTextarea
            v-model="description"
            autoresize
            :rows="2"
            :maxrows="6"
            :maxlength="maxSkillDescription"
            class="w-full"
            :placeholder="$t('settings.skillDescriptionPlaceholder')"
            :aria-label="$t('settings.skillDescription')"
          />
        </UFormField>
        <div v-if="source" class="flex h-[32rem] max-h-[60vh] flex-col rounded-md ring ring-accented">
          <LazyNoteSource v-model="content" compact :label="$t('note.source')" />
        </div>
        <!-- The box holds the height: the editor fills it, flex-1 would ignore a height of its own. -->
        <div v-else class="flex h-[32rem] max-h-[60vh] flex-col rounded-md ring ring-accented">
          <NoteWriter
            :model-value="start"
            compact
            :label="$t('settings.snippetContent')"
            @update:model-value="content = $event"
          />
        </div>
      </form>
    </template>
    <template #footer>
      <div class="flex w-full items-center gap-2">
        <UTooltip v-if="has('sourceMode')" :text="source ? $t('note.editor') : $t('note.source')">
          <UButton
            :icon="icons.source"
            color="neutral"
            variant="ghost"
            size="xs"
            :aria-label="$t('note.source')"
            :aria-pressed="source"
            @click="toggleSource"
          />
        </UTooltip>
        <UInputMenu
          v-model:search-term="query"
          :items="notes"
          label-key="title"
          ignore-filter
          :icon="icons.note"
          size="xs"
          class="w-56"
          :placeholder="$t('settings.snippetFromNote')"
          :aria-label="$t('settings.snippetFromNote')"
          @update:model-value="fromNote"
        />
        <UButton class="ms-auto" :label="$t('common.cancel')" color="neutral" variant="ghost" @click="emit('close')" />
        <UButton type="submit" form="snippet" :label="$t('settings.save')" :disabled="!ready" />
      </div>
    </template>
  </UModal>
</template>
