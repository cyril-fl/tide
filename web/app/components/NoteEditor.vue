<script setup lang="ts">
import type { Editor } from '@tiptap/vue-3';
import type { FetchError } from 'ofetch';
import type { Item, ItemDetail } from '~/types/items';
import type { Changes } from '~/utils/saver';

const { icons } = useIcons();
const { has, ready } = usePro();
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
const { confirm, prompt, resolveConflict } = useDialogs();
const { removeItem } = useItems();
const tabs = useTabs();
const baseURL = useRuntimeConfig().public.apiBase;
const toast = useToast();

const id = ref(props.noteId);
const parent = ref(props.parentId);
const path = ref('');
const title = ref<string>();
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
// The version the text is written over (#62): once another device changed the note, the API answers 409 and nothing more is sent.
let version: string | undefined;
// The text on the API as this editor last saw it: a moved note gets a new updated_at, not a new text.
let saved = '';
// The version saved, for the history in the context panel to read again.
const savedAt = ref<string>();
let stale = false;
// The banner of a change made elsewhere while typing here: one at a time, gone once merged.
const CHANGED_LIVE = 'note-changed-live';

const saver = createSaver(send);
const editorRef = useTemplateRef<{ editor?: Editor }>('editor');

async function send(changes: Changes): Promise<boolean | undefined> {
  if (id.value && Object.values(changes).every((value) => value === undefined)) return;
  // The API refuses a note with no content: a new one waits for its first text.
  if (!id.value && !changes.content) return false;
  if (stale) return false;

  saving.value = true;
  try {
    await (id.value ? patchNote(changes) : createNote(changes));
    failed.value = false;
  } catch (error) {
    failed.value = true;
    stale = (error as FetchError).status === 409;
    if (stale && changes.content !== undefined) void mergeConflict(changes.content);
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
  id.value = item.id;
  emit('created', item.id);
  const note = await api<ItemDetail>(`/api/notes/${item.id}`);
  remember(note);
  await readTags(changes, note);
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

// After a 409 (#78): the note as the API has it now, merged by lines with the text typed here, from the text both started from.
// Changes in different places merge on their own; in the same place the conflicts dialog asks, the text typed here kept in the history first.
// The merged text then replaces the text as if typed. A locked note or a failure: the toast offers to reload.
async function mergeConflict(mine: string) {
  toast.remove(CHANGED_LIVE);
  try {
    const note = await api<ItemDetail>(`/api/notes/${id.value}`, { quiet: true });
    if (note.readonly) throw new Error('locked on another device');
    const parts = merge(saved, mine, note.content ?? '');
    let text = mergedText(parts);
    if (parts.some((part) => !('lines' in part))) {
      await api(`/api/notes/${id.value}/versions`, { method: 'POST', body: { content: mine }, quiet: true });
      text = (await resolveConflict(parts)) ?? text;
    } else toast.add({ title: t('note.merged'), color: 'success' });
    remember(note);
    saver.take(); // Refused, the merged text replaces it.
    stale = false;
    failed.value = false;
    setText(text);
  } catch {
    const actions = [{ label: t('note.reload'), onClick: reloadStale }];
    toast.add({ title: t('note.changedElsewhere'), color: 'error', duration: 0, actions });
  }
}

// When the merge fails (#78): the text typed here is kept as a version marked conflict, then the page reads the note again from the API.
// Not kept, nothing reloads: the text stays on screen, the toast of useApi says why.
async function reloadStale() {
  const content = source.value ?? cleanMarkdown(editorRef.value?.editor?.getMarkdown() ?? '');
  try {
    await api(`/api/notes/${id.value}/versions`, { method: 'POST', body: { content }, tooLarge: t('note.tooLarge') });
  } catch {
    return;
  }
  saver.take(); // Refused anyway: closing the page must not send it again.
  location.reload();
}

function remember(note: ItemDetail) {
  version = note.item.updated_at ?? note.item.created_at; // A note never edited has no updated_at.
  saved = note.content ?? '';
  savedAt.value = version;
}

// The API turns the #tags of the text into tags and its [[links]] into note ids: the sidebar, the related notes and the graph follow when they or the title change.
async function readTags(changes: Changes, note: ItemDetail) {
  if (changes.content === undefined) return;
  showResolvedLinks(changes.content, note.content ?? '');
  const changed =
    note.tags?.join() !== tags.value.join() ||
    linkedNotes(note.content ?? '') !== links ||
    note.item.title !== title.value;
  tags.value = note.tags ?? [];
  links = linkedNotes(note.content ?? '');
  title.value = note.item.title;
  if (changed) await nuxtApp.callHook('note:changed', id.value);
}

// The API points the typed [[links]] to their note: the editor shows them resolved, without touching the cursor or the undo history.
function showResolvedLinks(sent: string, saved: string) {
  const editor = editorRef.value?.editor;
  const links = resolvedLinks(sent, saved);
  if (!editor || !links.size) return;
  const { tr } = editor.state;
  editor.state.doc.descendants((node, pos) => {
    const link =
      ['wikiLink', 'noteEmbed'].includes(node.type.name) &&
      !node.attrs.id &&
      links.get(node.attrs.target.toLowerCase());
    if (link) tr.setNodeMarkup(pos, undefined, link);
  });
  if (tr.docChanged) editor.view.dispatch(tr.setMeta('addToHistory', false));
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
    readonly.value = !!note.readonly;
    remember(note);
    place(note);
    isEmpty.value = false;
  } catch {
    notFound.value = true;
    tabs.drop(props.noteId);
  } finally {
    loading.value = false;
  }
}
load();

// The note's tab takes its title once loaded, and follows it when renamed (#128). The page's title reads it too.
watch([id, title, loading], ([note, name]) => note && !loading.value && !notFound.value && tabs.title(note, name), {
  immediate: true,
});

function place(note: ItemDetail) {
  path.value = note.path.slice(0, note.path.lastIndexOf('/')) || '/';
  parent.value = note.item.parent_id ?? undefined;
}
// The note moved from the Cmd K palette or locked from a menu: its path and lock follow when the views read again, without holding them up, and its version when its text is the one saved.
const unhook = nuxtApp.hook('app:data:refresh', () => {
  if (!id.value) return;
  api<ItemDetail>(`/api/notes/${id.value}`, { quiet: true }).then(
    (note) => {
      place(note);
      readonly.value = !!note.readonly;
      if (note.content === saved) remember(note);
      // Changed on the API (an agent, another device, a change across notes) while nothing typed here waits: the text follows, or a later edit would write the old one back.
      else if (saver.isIdle() && !stale) showText(note);
      // Typed meanwhile: the next save meets the 409 and merges both; the banner merges now.
      else if (!stale)
        toast.add({
          id: CHANGED_LIVE,
          title: t('note.changedLive'),
          color: 'warning',
          duration: 0,
          actions: [{ label: t('note.reload'), onClick: () => void saver.flush() }],
        });
    },
    () => {},
  );
});
onBeforeUnmount(unhook);

function save(content: string) {
  isEmpty.value = !content;
  saver.push({ content: content || undefined });
}

function onContent(markdown: string) {
  if (touched.value && !readonly.value) save(markdown);
}

// What is typed before goes first: the API refuses it once locked.
async function toggleLock() {
  await saver.flush();
  const note = await api<ItemDetail>(`/api/notes/${id.value}`, {
    method: 'PATCH',
    body: { readonly: !readonly.value },
  });
  readonly.value = !!note.readonly;
  await nuxtApp.callHook('note:changed', id.value);
}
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
const footer = useTemplateRef<{ showHistory: () => void }>('footer');
const { branchMenu } = useNoteForks({
  id,
  readonly,
  failed,
  saver,
  showSaved,
  showHistory: () => footer.value?.showHistory(),
});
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
function onSource(text: string) {
  source.value = text;
  if (has('wordCount')) words.value = countWords(text);
  save(text.trim());
}

// The Cmd K palette renames the open note here, so the editor follows: its first heading takes the title, or one is added on top.
// TODO: the marks and #tags of that heading are replaced too, keep them if renamed headings lose tags.
const renaming = useState<(() => Promise<void>) | undefined>('rename-note');
async function rename() {
  const next = (
    await prompt({ title: t('items.renameNote'), value: displayTitle(title.value, ''), action: t('common.rename') })
  )?.trim();
  if (!next || next === title.value) return;
  if (readonly.value) return void toast.add({ title: t('note.locked'), color: 'warning' });
  touched.value = true;
  if (source.value !== undefined) return onSource(retitle(source.value, next));
  const editor = editorRef.value?.editor;
  if (!editor) return;
  const { tr, doc, schema } = editor.state;
  const first = outline.value[0];
  const node = first && doc.nodeAt(first.pos);
  if (first && node) tr.insertText(next, first.pos + 1, first.pos + node.nodeSize - 1);
  else tr.insert(0, schema.nodes.heading!.create({ level: 1 }, schema.text(next)));
  editor.view.dispatch(tr);
}
watchEffect(() => props.current && (renaming.value = rename));
onBeforeUnmount(() => renaming.value === rename && (renaming.value = undefined));

function closeBody(changes: Changes) {
  return JSON.stringify(id.value ? { ...changes, updated_at: version } : { ...changes, parent_id: parent.value });
}
// A keepalive body is limited to 64 KiB (beacon too): beyond it the browser refuses the request.
const fitsKeepalive = (body: string) => new Blob([body]).size <= 64 * 1024;

function saveOnClose() {
  if (id.value && isEmpty.value) {
    saver.take();
    fetch(`${baseURL}/api/notes/${id.value}`, { method: 'DELETE', keepalive: true, credentials: 'include' });
    return;
  }
  if (saver.isBusy() && !id.value) return; // The note is being created: a second POST would duplicate it.
  const changes = saver.take();
  if (!changes || (!id.value && !changes.content)) return;

  const body = closeBody(changes);
  if (!fitsKeepalive(body)) {
    saver.push(changes);
    return void saver.flush(); // A plain request: the page hidden lives on, a closing tab was held by holdLongNote.
  }
  const url = `${baseURL}/api/notes${id.value ? `/${id.value}` : ''}`;
  // Refused or not sent, the changes go back in the queue: a page that lives on sends them again, its errors shown (#90).
  return fetch(url, {
    method: id.value ? 'PATCH' : 'POST',
    body,
    keepalive: true,
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
  }).then(
    (response) => {
      if (!response.ok) saver.push(changes);
      return response;
    },
    () => void saver.push(changes),
  );
}
useEventListener(window, 'pagehide', saveOnClose);

// A closing tab cancels a plain request: for a note too long for keepalive, the browser asks to wait while it goes.
// TODO: iOS has no beforeunload, a note over 64 KiB closed from the app switcher within 1.5 s of typing loses those words; fix with a diff PATCH if it happens.
function holdLongNote(event: BeforeUnloadEvent) {
  const changes = saver.take();
  if (!changes) return;
  saver.push(changes);
  if (fitsKeepalive(closeBody(changes))) return;
  event.preventDefault();
  void saver.flush();
}
useEventListener(window, 'beforeunload', holdLongNote);

// iOS sends no pagehide on a lock or an app switch, and freezes the 1.5 s timer (#65). The page lives on:
// the answer gives the editor its new version, or the next PATCH would be stale. An emptied note is not trashed on a mere switch.
async function saveOnHide() {
  if (document.visibilityState !== 'hidden' || isEmpty.value || saver.isBusy()) return;
  const response = await saveOnClose();
  if (!response?.ok) return;
  if (id.value) return remember(await response.json());
  const item: Item = await response.json();
  id.value = item.id;
  emit('created', item.id);
  remember(await api<ItemDetail>(`/api/notes/${item.id}`));
}
useEventListener(document, 'visibilitychange', saveOnHide);

// A failed save waits in the queue: one stops typing after a cut, so the network or the page coming back sends it (#259).
useEventListener(window, 'online', () => void saver.flush());
useEventListener(document, 'visibilitychange', () => {
  if (document.visibilityState === 'visible') void saver.flush();
});

// Leaving the note: what is typed goes first, a save failed asks before it is lost.
async function leave() {
  if (isEmpty.value) {
    saver.take();
    return true;
  }
  await saver.flush();
  if (!failed.value) return true;
  const confirmed = await confirm({
    title: t('note.unsaved'),
    description: t('note.unsavedDescription'),
    action: t('note.leaveAnyway'),
  });
  return confirmed === true;
}
// Leaving the note page. Within it, the panels call leave before another note replaces this one (useTabs), as the editor
// is replaced by key: an edit unsent would be lost with it.
onBeforeRouteLeave(leave);
if (props.panelId) tabs.leaves.set(props.panelId, leave);
onBeforeUnmount(() => props.panelId && tabs.leaves.get(props.panelId) === leave && tabs.leaves.delete(props.panelId));

// A note left empty goes to the trash, with its last saved content. Not while typing: clearing it to rewrite it must not close it.
onBeforeUnmount(async () => {
  if (!id.value || !isEmpty.value) return;
  await saver.flush(); // A save in progress would fail on a removed note.
  await removeItem({ id: id.value, kind: 'note' });
});

// The headings of the note, for the context panel: a click scrolls the text to one, without moving the cursor.
const panel = useContextPanel();
const panelDrawn = useState('context-drawn', () => false);
const outline = ref<{ level: number; text: string; pos: number }[]>([]);
function readOutline(editor: Editor) {
  const headings: typeof outline.value = [];
  editor.state.doc.forEach((node, pos) => {
    if (node.type.name === 'heading' && node.textContent)
      headings.push({ level: node.attrs.level, text: node.textContent, pos });
  });
  outline.value = headings;
}
const words = ref(0);
function readText(editor: Editor) {
  readOutline(editor);
  if (has('wordCount')) words.value = countWords(editor.getText());
}
watch(
  () => editorRef.value?.editor,
  (editor) => {
    if (!editor) return;
    readText(editor);
    editor.on('update', () => readText(editor));
  },
);
function scrollTo(pos: number, behavior: ScrollBehavior = 'smooth') {
  (editorRef.value?.editor?.view.nodeDOM(pos) as HTMLElement | null)?.scrollIntoView({ behavior, block: 'start' });
}
// A [[Note#Heading]] link opens /notes/<id>#<heading>: the text scrolls to it once read, a frame later, once in the page.
// One opened beside reads it from useSplit's headingBeside.
const route = useRoute();
const { headingBeside } = useSplit();
const beside = headingBeside.value?.id === id.value ? headingBeside.value?.heading : '';
if (beside) headingBeside.value = null;
const stopHeading = watch(outline, (headings) => {
  // Only the note of the address or the one just opened beside: another panel's note has no heading asked for.
  const target = beside || (route.params.id === id.value ? decodeURIComponent(route.hash.slice(1)) : '');
  const heading = headings.find((other) => sameHeading(other.text, target));
  if (!target || heading) stopHeading();
  if (heading) requestAnimationFrame(() => scrollTo(heading.pos, 'instant'));
});

const status = computed(() => {
  if (failed.value) return t('note.notSaved');
  if (isEmpty.value && id.value) return t('note.emptyWillTrash');
  if (saving.value) return t('note.saving');
  return '';
});
</script>

<template>
  <div v-if="notFound" class="flex flex-1 flex-col">
    <UDashboardSidebarToggle v-if="toggle" color="neutral" variant="ghost" size="sm" class="mx-7 mt-4 self-start" />
    <UEmpty
      :icon="icons.noteNotFound"
      :title="$t('note.notFound')"
      :description="$t('note.notFoundDescription')"
      :actions="[{ label: $t('common.backToNotes'), icon: icons.home, color: 'neutral', variant: 'subtle', to: '/' }]"
    />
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
      ref="footer"
      :note-id="id"
      :path="path"
      :status="status"
      :failed="failed"
      :words="words"
      :readonly="readonly"
      :source-mode="source !== undefined"
      :branch-menu="branchMenu"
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
