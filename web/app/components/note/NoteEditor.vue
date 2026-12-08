<script setup lang="ts">
import type { Editor } from '@tiptap/vue-3';
import type { Item, ItemDetail } from '~/types/items';
import type { Changes } from '~/utils/saver';

const { icons } = useIcons();
const { has, ready } = usePlan();
const { t } = useI18n();

// start: the starting text of a new note, saved only once typed in. note: the note already read by the page, shown at once.
// panelId: the panel of the editor holding it (#253), current when the address shows it: it takes the renaming.
const props = defineProps<{
  noteId?: string;
  parentId?: string;
  start?: string;
  note?: ItemDetail;
  panelId?: string;
  current?: boolean;
  /** The first panel holds the sidebar's toggle, in its toolbar row, on a small screen, unless its tab bar does. */
  toggle?: boolean;
}>();
const emit = defineEmits<{ created: [id: string] }>();

const api = useApi();
const nuxtApp = useNuxtApp();
const tabs = useTabs();

const id = ref(props.noteId);
const parent = ref(props.parentId);
const path = ref('');
const title = ref<string>();
const fork = ref<number>(); // its number when it is a fork, beside its title, its original's
const tags = ref<string[]>([]);
let links = '';
const initialContent = ref(props.start ?? '');
const loading = ref(!!props.noteId);
const notFound = ref(false);
// Locked read-only: the API refuses its content, the editor and the source mode only read.
const readonly = ref(false);

const failed = ref(false);
const saving = ref(false);
const isEmpty = ref(!props.noteId);
// The editor can change its document while loading: only what follows a user interaction is an edit,
// or merely opening a note would rewrite the markdown written with the CLI. Pointerdown too: a task checkbox takes no focus.
const touched = ref(false);
// The version the text is written over (#62): once another device changed the note, the API answers 409.
let version: string | undefined;
// The text on the API as this editor last saw it: a moved note gets a new updated_at, not a new text.
let saved = '';
// The version saved, for the history in the context panel to read again.
const savedAt = ref<string>();

const draft = useNoteDraft(id);
const saver = createSaver(send, undefined, (changes) => draft.keep(changes, version, saved));
const editorRef = useTemplateRef<{ editor?: Editor }>('editor');

async function send(changes: Changes): Promise<boolean | undefined> {
  if (id.value && Object.values(changes).every((value) => value === undefined)) return;
  // The API refuses a note with no content: a new one waits for its first text.
  if (!id.value && !changes.content) return false;
  if (conflicts.stale()) return false;

  saving.value = true;
  try {
    await (id.value ? patchNote(changes) : createNote(changes));
    failed.value = false;
  } catch (error) {
    failed.value = true;
    conflicts.refused(error, changes);
    throw error;
  } finally {
    saving.value = false;
  }
}

async function createNote(changes: Changes) {
  const body = { ...changes, parent_id: parent.value };
  const item = await api<Item>('/api/notes', {
    method: 'POST',
    body,
    invalid: { [NO_PARENT]: t('items.parentInTrash') },
    tooLarge: t('note.tooLarge'),
  });
  created(item.id);
  const note = await api<ItemDetail>(`/api/notes/${item.id}`);
  remember(note);
  await readTags(changes, note);
}

function created(noteId: string) {
  id.value = noteId;
  emit('created', noteId);
}

async function patchNote(changes: Changes) {
  const body = { ...changes, updated_at: version };
  const note = await api<ItemDetail>(`/api/notes/${id.value}`, {
    method: 'PATCH',
    body,
    quiet: [409], // mergeConflict tells
    tooLarge: t('note.tooLarge'),
  });
  remember(note);
  await readTags(changes, note);
}

function remember(note: ItemDetail) {
  version = note.item.updated_at ?? note.item.created_at; // A note never edited has no updated_at.
  saved = note.content ?? '';
  savedAt.value = version;
  if (version) notePreviewSaved(note.item.id, version, saved);
}

// The API turns the #tags of the text into tags and its [[links]] into note ids: the sidebar, the related notes and the graph follow when they or the title change.
async function readTags(changes: Changes, note: ItemDetail) {
  if (changes.content === undefined) return;
  showResolvedLinks(editorRef.value?.editor, changes.content, note.content ?? '');
  const changed =
    note.tags?.join() !== tags.value.join() ||
    linkedNotes(note.content ?? '') !== links ||
    note.item.title !== title.value;
  tags.value = note.tags ?? [];
  links = linkedNotes(note.content ?? '');
  title.value = note.item.title;
  if (changed) await nuxtApp.callHook('note:changed', id.value);
}

async function load() {
  if (!props.noteId) return;
  try {
    // No await when the page read it: the first render already shows the note.
    const note = props.note ?? (await api<ItemDetail>(`/api/notes/${props.noteId}`, { quiet: true }));
    initialContent.value = note.content ?? '';
    tags.value = note.tags ?? [];
    links = linkedNotes(initialContent.value);
    title.value = note.item.title;
    fork.value = note.item.fork;
    readonly.value = !!note.readonly;
    remember(note);
    place(note);
    isEmpty.value = false;
    const unsent = draft.unsent(note); // Over the version it was typed on: changed meanwhile, the 409 merges both.
    if (unsent) [version, saved, initialContent.value] = [unsent.version, unsent.base, unsent.content ?? ''];
    if (unsent) saver.push({ content: unsent.content, restore: unsent.restore }); // Not flushed: the setup is not over.
  } catch {
    draft.lost(props.noteId);
    notFound.value = true;
    tabs.drop(props.noteId);
  } finally {
    loading.value = false;
  }
}
load();

// The note's tab takes its title once loaded, and follows it when renamed (#128). The page's title reads it too.
watch(
  [id, title, fork, loading],
  ([note, name, number]) => note && !loading.value && !notFound.value && tabs.title(note, name, number),
  {
    immediate: true,
  },
);

function place(note: ItemDetail) {
  path.value = note.path.slice(0, note.path.lastIndexOf('/')) || '/';
  parent.value = note.item.parent_id ?? undefined;
}
const conflicts = useNoteConflicts({
  id,
  readonly,
  failed,
  saver,
  saved: () => saved,
  typed: () => source.value ?? cleanMarkdown(editorRef.value?.editor?.getMarkdown() ?? ''),
  remember,
  place,
  setText,
  showText,
});

function save(content: string) {
  isEmpty.value = !content;
  if (id.value) notePreviewTyped(id.value, content);
  saver.push({ content: content || undefined });
}

function onContent(markdown: string) {
  if (touched.value && !readonly.value) save(markdown);
}

const toggleLock = useNoteLock(id, readonly, saver);
// A version from the history (#61) replaces the text as if typed: saved by the usual PATCH, undone by Cmd Z.
// What is typed before is saved first: the restore then replaces the text as saved, which the API keeps (#94).
async function restoreVersion(content: string) {
  await saver.flush();
  saver.push({ restore: true });
  setText(content);
}
// The note as the API saved it, shown without being sent again; the sidebar, the related notes and the history follow.
async function showSaved(note: ItemDetail) {
  showText(note);
  await nuxtApp.callHook('note:changed', id.value);
}
function showText(note: ItemDetail) {
  remember(note);
  tags.value = note.tags ?? [];
  links = linkedNotes(saved);
  title.value = note.item.title;
  touched.value = false;
  if (source.value !== undefined) source.value = saved;
  else editorRef.value?.editor?.commands.setContent(saved, { contentType: 'markdown' });
}
const { mergeIn, rebase, unmerge } = useNoteForks({
  id,
  readonly,
  failed,
  saver,
  showSaved,
});
provide(branchActions, { mergeIn, rebase, unmerge });
// What is typed is saved before a fork is read from the API, from a menu outside the editor.
onScopeDispose(nuxtApp.hook('note:flush', async (note) => void (note === id.value && (await saver.flush()))));
// Replaces the text as if typed.
function setText(content: string) {
  touched.value = true;
  if (source.value !== undefined) {
    source.value = content;
    return onSource(content);
  }
  editorRef.value?.editor?.commands.setContent(content, { contentType: 'markdown' });
  save(content); // The same text gives no update, yet must go: the API has another one after a conflict.
}

// The markdown as text, in place of the editor; undefined in the editor. Back in the editor, it starts from that text.
const source = ref<string>();
function toggleSource() {
  if (source.value !== undefined) {
    initialContent.value = source.value;
    source.value = undefined;
    return;
  }
  const markdown = editorRef.value?.editor?.getMarkdown();
  source.value = markdown === undefined ? initialContent.value : cleanMarkdown(markdown);
}
useSourceShortcut(() => props.current, toggleSource);
function onSource(text: string) {
  source.value = text;
  if (has('wordCount')) words.value = countWords(text);
  save(text.trim());
}

const { outline, words, scrollTo } = useNoteOutline(editorRef, id);
useRenameNote({ current: () => props.current, title, readonly, touched, source, onSource, editorRef, outline });

useLeaveNote({ id, parent, isEmpty, failed, saver, panelId: props.panelId, version: () => version, remember, created });

const panel = useContextPanel();
const panelDrawn = useState('context-drawn', () => false);

const status = computed(() => {
  if (failed.value) return 'notSaved';
  if (isEmpty.value && id.value) return 'emptyWillTrash';
  if (saving.value) return 'saving';
  return id.value ? 'saved' : undefined;
});
</script>

<template>
  <div v-if="notFound" class="flex flex-1 flex-col">
    <!-- off-grid: mx-7, its icon in line with the text at px-8. -->
    <UDashboardSidebarToggle v-if="toggle" color="neutral" variant="ghost" size="sm" class="mx-7 mt-4 self-start" />
    <UEmpty
      :icon="icons.noteNotFound"
      :title="$t('note.notFound')"
      :description="$t('note.notFoundDescription')"
      :actions="[{ label: $t('common.backToNotes'), icon: icons.home, color: 'neutral', variant: 'subtle', to: '/' }]"
    />
    <PageFooter class="mt-auto" :crumbs="[{ label: $t('common.notes'), to: '/' }]" />
  </div>

  <!-- Only the text scrolls: a sticky toolbar inside the scroll moves with Safari's elastic bounce. -->
  <article
    v-else-if="!loading && ready"
    class="flex min-h-0 flex-1 flex-col pt-4"
    :data-note-id="id"
    :data-panel="panelId"
    @focusin="touched = true"
    @pointerdown.capture="touched = true"
  >
    <!-- Lazy: CodeMirror is loaded at the first use of the source mode, not with the page. -->
    <LazyNoteSource
      v-if="source !== undefined"
      :model-value="source"
      autofocus
      :readonly="readonly"
      :label="$t('note.source')"
      @update:model-value="onSource"
    />
    <NoteWriter
      v-else
      ref="editor"
      :model-value="initialContent"
      :note-id="id"
      :readonly="readonly"
      :placeholder="$t('note.placeholder')"
      :autofocus="!noteId"
      @update:model-value="onContent"
      @touch="touched = true"
    >
      <!-- TODO: the source mode has no toolbar, so no toggle on a phone: the sidebar opens again from the editor; add a row if missed. -->
      <template v-if="toggle" #leading>
        <UDashboardSidebarToggle color="neutral" variant="ghost" size="sm" />
      </template>
    </NoteWriter>

    <NoteFooter
      :note-id="id"
      :path="path"
      :status="status"
      :words="words"
      :readonly="readonly"
      :source-mode="source !== undefined"
      @lock="toggleLock"
      @restore="restoreVersion"
      @source="toggleSource"
    />

    <!-- Drawn by the layout beside the note, like the sidebar. -->
    <Teleport v-if="panel && panelDrawn" to="#context-panel" defer>
      <NoteContextPanel
        :note-id="id"
        :readonly="readonly"
        :saved-at="savedAt"
        :outline="outline"
        :source-mode="source !== undefined"
        @restore="restoreVersion"
        @scroll="scrollTo"
      />
    </Teleport>
  </article>
</template>
