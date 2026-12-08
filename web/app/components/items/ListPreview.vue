<script setup lang="ts">
// Around a list of notes (folder, tag, search): with the preview on, the list scrolls in its own pane and a plain click
// on a note shows it read only beside (#256), a double click opens it. Folders, ⌘-click, ⇧-click, the lasso and any
// click while a selection is made (useSelecting) stay the list's. On a phone the preview sits above the list, once a note is shown: the keyboard of an edit leaves it in sight.
const { active, shown } = usePreview();
const selecting = useSelecting();
const { icons } = useIcons();
onUnmounted(() => (shown.value = undefined));

// The same split as the notes side by side; the sizes kept per orientation, a double click on the line puts them back.
const phone = usePhone();
const wide = computed(() => !phone.value);
const splitter = useTemplateRef('splitter');
const min = useStackedMin(splitter);
const orientation = computed(() => (wide.value ? 'horizontal' : 'vertical'));
const sizes = useLocalStorage<Record<string, number[]>>('list-preview-sizes', {});
const mounts = ref(0);
// `order` says the panels' place on screen: reka-ui otherwise keeps their mount order, and the preview, mounted after
// the list but shown above it, turned the drag upside down.
const items = computed(() => {
  const kept = sizes.value[orientation.value];
  const list = {
    id: 'list',
    slot: 'list' as const,
    order: wide.value ? 0 : 1,
    defaultSize: kept?.[wide.value ? 0 : 1] ?? 40,
    minSize: wide.value ? 20 : min(160, 20),
  };
  const preview = {
    id: 'preview',
    slot: 'preview' as const,
    order: wide.value ? 1 : 0,
    defaultSize: kept?.[wide.value ? 1 : 0] ?? 60,
    minSize: wide.value ? 25 : min(160, 25),
  };
  if (!wide.value && !shown.value) return [list];
  return wide.value ? [list, preview] : [preview, list];
});
const keep = (layout: number[]) => layout.length > 1 && (sizes.value = { ...sizes.value, [orientation.value]: layout });
function reset(event: MouseEvent) {
  if (!(event.target as HTMLElement).closest('[data-slot="handle"]')) return;
  const { [orientation.value]: _, ...others } = sizes.value;
  sizes.value = others;
  mounts.value++;
}

function noteOf(event: MouseEvent) {
  const target = event.target as HTMLElement;
  const row = target.closest<HTMLElement>('[data-id]');
  return row && target.closest('a')?.getAttribute('href')?.startsWith('/notes/') ? row.dataset.id : undefined;
}

function preview(event: MouseEvent) {
  if (
    !active.value ||
    selecting.value ||
    event.button ||
    event.metaKey ||
    event.ctrlKey ||
    event.shiftKey ||
    event.altKey
  )
    return;
  const id = noteOf(event);
  if (!id) return;
  event.preventDefault();
  event.stopPropagation(); // The link must not open.
  shown.value = id;
}

function open(event: MouseEvent) {
  const id = active.value && !selecting.value && noteOf(event);
  if (id) return navigateTo(`/notes/${id}`);
}

// A [[link]] of the note shown is shown in its turn.
function follow(event: MouseEvent) {
  const id = (event.target as HTMLElement).closest<HTMLElement>('[data-note]')?.dataset.note;
  if (id) shown.value = id;
}
</script>

<template>
  <div v-if="!active" class="@container flex min-h-0 flex-1 flex-col">
    <slot />
  </div>
  <div v-else ref="splitter" class="flex min-h-0 flex-1" @dblclick="reset">
    <USplitter :key="mounts" :items="items" :orientation="orientation" class="min-h-0 flex-1" @layout="keep">
      <!-- The page whole in the list's pane: its bar, its list that scrolls, its footer. -->
      <template #list>
        <div class="@container flex min-h-0 min-w-0 flex-1 flex-col" @click.capture="preview" @dblclick="open">
          <slot />
        </div>
      </template>
      <template #preview>
        <section :aria-label="$t('folder.preview')" class="flex min-h-0 min-w-0 flex-1 flex-col" @click="follow">
          <NotePreview v-if="shown" :note-id="shown" />
          <UEmpty v-else :icon="icons.note" :title="$t('folder.previewEmpty')" class="m-auto" />
        </section>
      </template>
    </USplitter>
  </div>
</template>
