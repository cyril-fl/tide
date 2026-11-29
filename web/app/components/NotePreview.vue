<script setup lang="ts">
import type { ItemDetail } from '~/types/items';

// A note read only, beside a list (#256), a double click on the list opens it; unlocked, the editor itself takes its place, locked again at the next note.
const props = defineProps<{ noteId: string }>();
const { icons } = useIcons();
const api = useApi();
const { starterKit, extensions } = useNoteReader();

const note = ref<ItemDetail>();
const missing = ref(false);
const editing = ref(false);
async function load(id: string) {
  const read = await api<ItemDetail>(`/api/notes/${id}`, { quiet: true }).catch(() => undefined);
  if (props.noteId !== id) return;
  note.value = read;
  missing.value = !read;
}
watch(
  () => props.noteId,
  (id) => {
    editing.value = false;
    note.value = undefined;
    missing.value = false;
    load(id);
  },
  { immediate: true },
);
// Locked again, the text read shows what was just written.
watch(editing, (on) => !on && load(props.noteId));
// Locked from the editor in place, or a text replaced in several notes (no id): the preview reads its note again.
onScopeDispose(useNuxtApp().hook('note:changed', (id) => void ((!id || id === props.noteId) && load(props.noteId))));
const content = computed(() => note.value?.content ?? '');
const { shown } = usePreview();
</script>

<template>
  <UEmpty
    v-if="missing"
    :icon="icons.noteNotFound"
    :title="$t('note.notFound')"
    :description="$t('note.notFoundDescription')"
    class="m-auto"
  />
  <article v-else-if="note" class="flex min-h-0 flex-1 flex-col">
    <!-- The title stays in the text, as big as in the note. -->
    <header class="flex items-center justify-end gap-0.5 border-b border-default px-4 py-1 sm:px-8">
      <UIcon v-if="note.readonly" :name="icons.lock" :aria-label="$t('note.readonly')" class="size-4 text-muted" />
      <UTooltip v-else :text="editing ? $t('folder.previewRead') : $t('folder.previewEdit')">
        <UButton
          :icon="editing ? icons.unlock : icons.lock"
          color="neutral"
          variant="ghost"
          size="sm"
          :aria-label="editing ? $t('folder.previewRead') : $t('folder.previewEdit')"
          :aria-pressed="!editing"
          @click="editing = !editing"
        />
      </UTooltip>
      <!-- A touch screen has no double click: the note opens from here too. -->
      <UTooltip :text="$t('folder.previewOpen')">
        <UButton
          :icon="icons.expand"
          color="neutral"
          variant="ghost"
          size="sm"
          :aria-label="$t('folder.previewOpen')"
          :to="`/notes/${noteId}`"
        />
      </UTooltip>
      <UTooltip :text="$t('folder.previewClose')">
        <UButton
          :icon="icons.close"
          color="neutral"
          variant="ghost"
          size="sm"
          :aria-label="$t('folder.previewClose')"
          @click="shown = undefined"
        />
      </UTooltip>
    </header>
    <NoteEditor v-if="editing" :key="noteId" :note-id="noteId" />
    <div v-else class="min-h-0 flex-1 overflow-y-auto px-8 py-4">
      <UEditor
        :key="noteId"
        :model-value="content"
        content-type="markdown"
        :editable="false"
        :image="false"
        :mention="false"
        :starter-kit="starterKit"
        :extensions="extensions"
        :ui="{ base: 'px-0 sm:px-0' }"
      />
    </div>
  </article>
</template>
