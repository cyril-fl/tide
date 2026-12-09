<script setup lang="ts">
import type { Item, ItemDetail, LineChange, NoteVersion } from '~/types/items';

// Pro (#61): the texts the API kept before the edits of the note, newest first. Restoring hands one to the editor, which saves it as any edit.
// panel: the last versions listed in the context panel; otherwise a button under the text (no panel on a phone).
// savedAt: the updated_at of the note, the list reads again as it changes.
// menu: no button of its own, a menu opens it through show().
const props = defineProps<{ noteId: string; readonly?: boolean; panel?: boolean; menu?: boolean; savedAt?: string }>();
const emit = defineEmits<{ restore: [content: string] }>();

const { icons } = useIcons();
const { locale, t } = useI18n();
const api = useApi();

const open = ref(false);
const versions = ref<NoteVersion[]>([]);
const selected = ref<NoteVersion>();
// The text as saved, the newest entry of the lists, dated by its last save: it can be forked before any version
// exists, a note just imported too. Reactive, so the ref hands back this same object to compare with.
const latest = reactive<NoteVersion>({ id: '', created_at: '', conflict: false });
// Undated until the note is read.
const entries = computed(() => (latest.created_at ? [latest, ...versions.value] : versions.value));
// The panel shows the last few, the dialog all of them.
const shown = 5;

async function load() {
  const [list, note] = await Promise.all([
    api<NoteVersion[]>(`/api/notes/${props.noteId}/versions`, { quiet: true }),
    api<ItemDetail>(`/api/notes/${props.noteId}`, { quiet: true }),
  ]);
  versions.value = list;
  latest.created_at = note.item.updated_at ?? note.item.created_at;
}
if (props.panel) load();
// The API keeps a version at the first save after a 15 minute pause, at least one an hour, and on a restore:
// read the list again only then, not on each save (#97, #99).
let restored = false;
watch(
  () => props.savedAt,
  (savedAt, previous) => {
    const newest = versions.value[0]?.created_at;
    if (!props.panel || !savedAt) return;
    const since = (date?: string) => (date ? Date.parse(savedAt) - Date.parse(date) : Infinity);
    if (restored || since(previous) >= 15 * 60_000 || since(newest) >= 60 * 60_000) {
      restored = false;
      load();
    }
  },
);

defineExpose({ show });

async function show(version?: NoteVersion) {
  open.value = true;
  current.value = undefined;
  // Cleared first, so opening on the same entry reads its text again.
  selected.value = undefined;
  await load();
  selected.value = entries.value.find((other) => other === version || other.id === version?.id) ?? latest;
}

// A text refused by a 409 says so (#78).
const label = (version: NoteVersion) =>
  new Date(version.created_at).toLocaleString(locale.value, { dateStyle: 'medium', timeStyle: 'short' }) +
  (version.conflict ? ` · ${t('history.conflict')}` : '');

// The comparison (#78): the version against the text as saved, read when asked; lines of the version only struck, of the text only underlined.
const current = ref<string>();
async function compare() {
  if (current.value !== undefined) return void (current.value = undefined);
  current.value = (await api<ItemDetail>(`/api/notes/${props.noteId}`)).content ?? '';
}
// The list has no texts (#99): the selected version's and the one before it are read, the answer of an older click dropped.
const text = ref<string>();
const before = ref<string>();
const read = async (version: NoteVersion) =>
  (version === latest
    ? await api<ItemDetail>(`/api/notes/${props.noteId}`)
    : await api<NoteVersion>(`/api/notes/${props.noteId}/versions/${version.id}`)
  ).content ?? '';
watch(selected, async (version) => {
  text.value = undefined;
  before.value = undefined;
  if (!version) return;
  const older = entries.value[entries.value.indexOf(version) + 1];
  const [mine, previous] = await Promise.all([read(version), older && read(older)]);
  if (selected.value === version) [text.value, before.value] = [mine, previous];
});

// The changes shown: against the text as saved when compared, otherwise, as git shows a commit, what the version
// changed from the one before it; the oldest has none. Compared by POST /api/diff, the answer of an older pair dropped.
const changes = ref<LineChange[]>();
let asked = 0;
watch([text, before, current], async ([after, previous, saved]) => {
  const ask = ++asked;
  const pair =
    after === undefined
      ? undefined
      : saved !== undefined
        ? [after, saved]
        : previous !== undefined
          ? [previous, after]
          : undefined;
  const found = pair
    ? await api<LineChange[]>('/api/diff', { method: 'POST', body: { before: pair[0], after: pair[1] } }).catch(
        () => undefined,
      )
    : undefined;
  if (ask === asked) changes.value = found;
});

function restore() {
  if (text.value === undefined || selected.value === latest) return;
  restored = true;
  emit('restore', text.value);
  open.value = false;
}

// A fork: the selected version as a new note beside this one, with the note's title: its number tells it apart.
// Its text carries its own #tags (#115): passing the note's current ones would stamp today's state on it.
async function fork() {
  if (text.value === undefined || !selected.value) return;
  const note = await api<ItemDetail>(`/api/notes/${props.noteId}`);
  const title = note.item.title ?? '';
  // Beside the note, which the fork remembers: its merge brings the fork's changes back.
  const item = await api<Item>(`/api/notes/${props.noteId}/forks`, {
    method: 'POST',
    body: { content: retitle(text.value, title) },
  });
  open.value = false;
  await navigateTo(`/notes/${item.id}`);
}
</script>

<template>
  <!-- Folds like the related notes above it. -->
  <UCollapsible v-if="panel" default-open as="section" :aria-label="$t('history.title')">
    <template #default="{ open: unfolded }">
      <div class="flex items-center py-2">
        <UButton
          :label="$t('history.panelTitle', { count: entries.length })"
          :trailing-icon="unfolded ? icons.chevronDown : icons.chevronUp"
          color="neutral"
          variant="ghost"
          size="xs"
          class="-ml-2"
        />
      </div>
    </template>
    <template #content>
      <div class="pb-4">
        <UButton
          v-for="version in entries.slice(0, shown)"
          :key="version.id"
          :label="label(version)"
          color="neutral"
          variant="link"
          block
          class="justify-start px-0 py-1 text-sm"
          @click="show(version)"
        />
        <UButton
          v-if="entries.length > shown"
          :label="$t('history.all', { count: entries.length })"
          variant="link"
          size="xs"
          class="px-0 py-1"
          @click="show()"
        />
      </div>
    </template>
  </UCollapsible>
  <IconButton v-else-if="!menu" :icon="icons.history" :label="$t('history.title')" size="xs" @click="show()" />

  <AppDialog v-model:open="open" :title="$t('history.title')" wide @close="open = false">
    <template #body>
      <div class="flex flex-col gap-4 sm:flex-row">
        <nav class="flex shrink-0 flex-col sm:w-48" :aria-label="$t('history.title')">
          <UButton
            v-for="version in entries"
            :key="version.id"
            :label="label(version)"
            color="neutral"
            :variant="version === selected ? 'soft' : 'ghost'"
            size="sm"
            :aria-pressed="version === selected"
            @click="selected = version"
          />
        </nav>
        <div v-if="changes" class="max-h-[60vh] min-w-0 flex-1 overflow-y-auto text-sm">
          <component
            :is="{ same: 'span', removed: 'del', added: 'ins' }[change.kind]"
            v-for="(change, index) in changes"
            :key="index"
            class="block whitespace-pre-wrap"
            :class="{ same: '', removed: 'bg-error/10 text-error', added: 'bg-success/10 text-success' }[change.kind]"
            >{{ change.lines.join('\n') }}</component
          >
        </div>
        <!-- Not while the changes are on their way: the text would flash before them. -->
        <pre
          v-else-if="selected && current === undefined && before === undefined"
          class="max-h-[60vh] min-w-0 flex-1 overflow-y-auto font-sans text-sm whitespace-pre-wrap"
          >{{ text }}</pre>
      </div>
    </template>
    <template #aside>
      <IconButton
        :icon="icons.compare"
        :label="$t('history.compare')"
        variant="outline"
        :disabled="!selected || selected === latest"
        :aria-pressed="current !== undefined"
        @click="compare"
      />
    </template>
    <template #actions>
      <IconButton
        :icon="icons.fork"
        :label="$t('history.fork')"
        variant="outline"
        :disabled="text === undefined"
        @click="fork"
      />
      <IconButton
        :icon="icons.restore"
        :label="$t('history.restore')"
        color="primary"
        variant="solid"
        :disabled="text === undefined || readonly || selected === latest"
        @click="restore"
      />
    </template>
  </AppDialog>
</template>
