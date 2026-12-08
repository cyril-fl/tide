<script setup lang="ts">
import type { FetchError } from 'ofetch';
import type { Item } from '~/types/items';

// A note written over the page, in the note's own editor, sized as the ⌘K palette: ⌘↵ creates it in the account's
// quick note folder. Until then its text is a draft on the account, saved as typed: closed, or on another device, it comes back.
// TODO: purgefiles does not read the draft, so an image pasted in it goes after the trash retention; cite drafts there if drafts live that long.
const open = useState('quick-note-open', () => false);
const api = useApi();
const patchMe = usePatchMe();
const { data: me, refresh } = useMe();
const toast = useToast();
const { t } = useI18n();
const { icons } = useIcons();
const destinations = useDestinations();

const start = ref<string>();
const text = ref('');
let saved = '';
let timer: ReturnType<typeof setTimeout> | undefined;
const creating = ref(false);

// The account read again: the draft may have been written on another device since.
watch(open, async (isOpen) => {
  if (!isOpen) return void saveDraft();
  start.value = undefined;
  await refresh().catch(() => undefined);
  saved = text.value = start.value = me.value?.quick_note_draft ?? '';
});

const folder = computed(() => me.value?.quick_note_folder || undefined);
const where = computed(() => destinations.value.find((place) => place.value === (folder.value ?? ROOT))?.path ?? '/');

function onText(next: string) {
  text.value = next;
  clearTimeout(timer);
  timer = setTimeout(saveDraft, 800);
}

async function saveDraft() {
  clearTimeout(timer);
  timer = undefined;
  if (text.value === saved) return;
  saved = text.value;
  await patchMe({ quick_note_draft: text.value }).catch(() => undefined);
}

const post = (content: string, parent_id?: string) =>
  api<Item>('/api/notes', {
    method: 'POST',
    body: { content, parent_id },
    quiet: [400],
    tooLarge: t('note.tooLarge'),
  });

// The folder gone or in the trash since it was picked: the note goes to the root, and so do the next ones.
async function createNote(content: string): Promise<Item | undefined> {
  try {
    return await post(content, folder.value);
  } catch (error) {
    const message: string = (error as FetchError).data?.error ?? '';
    if ((error as FetchError).status !== 400) return;
    if (!folder.value || !message.includes(NO_PARENT)) {
      toast.add({ title: message || t('api.failed'), color: 'error' });
      return;
    }
    const item = await post(content).catch(() => undefined);
    if (!item) return;
    toast.add({ title: t('quickNote.folderGone'), color: 'warning' });
    await patchMe({ quick_note_folder: '' }).catch(() => undefined);
    return item;
  }
}

async function create() {
  if (!text.value.trim() || creating.value) return;
  creating.value = true;
  clearTimeout(timer);
  try {
    const item = await createNote(text.value);
    if (!item) return;
    saved = text.value = '';
    open.value = false;
    await patchMe({ quick_note_draft: '' }).catch(() => undefined);
    await refreshNuxtData();
    toast.add({
      title: t('quickNote.created'),
      actions: [{ label: t('quickNote.open'), onClick: () => void navigateTo(`/notes/${item.id}`) }],
    });
  } finally {
    creating.value = false;
  }
}

// Captured: the editor takes ⌘↵ for a line break, and Escape to select the block around the cursor. Escape still
// closes a menu of the editor first (/, [[, #).
function onKey(event: KeyboardEvent) {
  const submit = event.key === 'Enter' && (event.metaKey || event.ctrlKey);
  const close = event.key === 'Escape' && !document.querySelector('[role="menu"], [role="listbox"]');
  if (!submit && !close) return;
  event.preventDefault();
  event.stopPropagation();
  if (submit) void create();
  else open.value = false;
}
</script>

<template>
  <UModal
    v-model:open="open"
    :title="$t('quickNote.title')"
    :close="false"
    :ui="{
      content: paletteSize,
      header: 'sr-only',
      body: 'flex min-h-0 flex-1 flex-col p-0 pt-2 sm:p-0 sm:pt-2',
      footer: 'px-8 py-2 sm:px-8',
    }"
  >
    <template #body>
      <div class="flex min-h-0 flex-1 flex-col" @keydown.capture="onKey">
        <NoteWriter
          v-if="start !== undefined"
          :model-value="start"
          autofocus
          :label="$t('quickNote.title')"
          :placeholder="$t('quickNote.placeholder')"
          @update:model-value="onText"
        />
      </div>
    </template>
    <template #footer>
      <div class="flex w-full items-center gap-2">
        <UIcon :name="icons.folder" class="size-4 shrink-0 text-muted" />
        <span class="min-w-0 flex-1 truncate text-xs text-muted">{{ where }}</span>
        <UButton :label="$t('common.cancel')" color="neutral" variant="ghost" size="sm" @click="open = false" />
        <UButton :label="$t('common.create')" :disabled="!text.trim()" :loading="creating" size="sm" @click="create" />
      </div>
    </template>
  </UModal>
</template>
