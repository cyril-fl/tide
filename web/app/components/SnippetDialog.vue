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
// The editor has no maxlength: a longer description, refused by the server once the dialog is closed, would be lost.
const ready = computed(
  () =>
    !!name.value.trim() &&
    !nameError.value &&
    (!props.skill || (!!description.value.trim() && description.value.trim().length <= maxSkillDescription)),
);

// Three writers, one toolbar on top: the one last focused shows its own there, the bar acts on it.
type Field = 'name' | 'description' | 'content';
const active = ref<Field>('name');
// The writers keep their own text: handing back what they write would start them again on every key.
// They read start again only when it changes: the source mode, on its way out, and a note picked.
const start = reactive({ name: name.value, description: description.value, content: content.value });
// The source mode shows the fields as one SKILL.md, read back into them on the way out.
const source = ref(false);
const file = ref('');
function toggleSource() {
  if (source.value) {
    const read = parseSkillFile(file.value);
    name.value = read.name ?? name.value;
    description.value = read.description ?? description.value;
    content.value = read.content;
    Object.assign(start, { name: name.value, description: description.value, content: content.value });
  } else file.value = skillFile(name.value, content.value, props.skill ? description.value : undefined);
  source.value = !source.value;
}
// Full screen for a long content: the editor takes the height the modal gains.
const fullscreen = ref(false);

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
  if (source.value) toggleSource(); // The fields first, read back from the file: the note fills them.
  const detail = await api<ItemDetail>(`/api/notes/${note.id}`);
  content.value = withoutTitle(detail.content ?? '');
  if (!name.value.trim() && !props.skill) name.value = note.title;
  Object.assign(start, { name: name.value, content: content.value });
}

function submit() {
  if (!ready.value) return;
  const value = { name: name.value.trim(), content: content.value };
  emit('close', props.skill ? { ...value, description: description.value.trim() } : value);
}
</script>

<template>
  <UModal
    :title="title"
    :close="false"
    :fullscreen="fullscreen"
    :ui="{ content: fullscreen ? undefined : 'max-w-2xl' }"
    @update:open="emit('close')"
  >
    <template #body>
      <form id="snippet" class="flex flex-col gap-2" :class="{ 'h-full': fullscreen }" @submit.prevent="submit">
        <div class="flex items-center gap-1 border-b border-muted">
          <UTooltip :text="fullscreen ? $t('settings.snippetExitFullscreen') : $t('settings.snippetFullscreen')">
            <UButton
              :icon="fullscreen ? icons.unfocus : icons.focus"
              color="neutral"
              variant="ghost"
              size="xs"
              :aria-label="$t('settings.snippetFullscreen')"
              :aria-pressed="fullscreen"
              @click="fullscreen = !fullscreen"
            />
          </UTooltip>
          <!-- The active writer's toolbar comes here. -->
          <div id="snippet-toolbar" class="min-w-0 flex-1" />
          <UInputMenu
            v-model:search-term="query"
            :items="notes"
            label-key="title"
            ignore-filter
            :icon="icons.note"
            size="xs"
            class="w-40 shrink-0"
            :placeholder="$t('settings.snippetFromNote')"
            :aria-label="$t('settings.snippetFromNote')"
            @update:model-value="fromNote"
          />
        </div>
        <!-- The box holds the height: the content fills it, flex-1 would ignore a height of its own. -->
        <div
          class="flex flex-col divide-y divide-accented overflow-hidden rounded-md ring ring-accented"
          :class="fullscreen ? 'min-h-0 flex-1' : 'h-[36rem] max-h-[65vh]'"
        >
          <LazyNoteSource v-if="source" v-model="file" compact :label="$t('note.source')" />
          <template v-else>
            <div class="flex shrink-0 flex-col" @focusin="active = 'name'">
              <NoteWriter
                :model-value="start.name"
                compact
                autofocus
                toolbar-to="#snippet-toolbar"
                :hide-toolbar="active !== 'name'"
                :placeholder="skill ? $t('settings.skillNamePlaceholder') : $t('settings.snippetName')"
                :label="$t('settings.snippetName')"
                @update:model-value="name = $event"
              />
            </div>
            <div v-if="skill" class="flex max-h-40 shrink-0 flex-col" @focusin="active = 'description'">
              <NoteWriter
                :model-value="start.description"
                compact
                toolbar-to="#snippet-toolbar"
                :hide-toolbar="active !== 'description'"
                :placeholder="$t('settings.skillDescriptionPlaceholder')"
                :label="$t('settings.skillDescription')"
                @update:model-value="description = $event"
              />
            </div>
            <div class="flex min-h-0 flex-1 flex-col" @focusin="active = 'content'">
              <NoteWriter
                :model-value="start.content"
                compact
                toolbar-to="#snippet-toolbar"
                :hide-toolbar="active !== 'content'"
                :label="$t('settings.snippetContent')"
                @update:model-value="content = $event"
              />
            </div>
          </template>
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
        <!-- Beside the save it holds back: under the block, the full height editor pushed it out of sight. -->
        <p v-if="skill" class="text-xs" :class="nameError ? 'text-error' : 'text-muted'">
          {{ $t('settings.skillNameHelp') }}
        </p>
        <UButton class="ms-auto" :label="$t('common.cancel')" color="neutral" variant="ghost" @click="emit('close')" />
        <UButton type="submit" form="snippet" :label="$t('settings.save')" :disabled="!ready" />
      </div>
    </template>
  </UModal>
</template>
