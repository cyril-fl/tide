<script setup lang="ts">
import type { ImportResult } from '~/types/items';

const emit = defineEmits<{ close: [] }>();

const { t, locale } = useI18n();
const { icons } = useIcons();
const upload = useUpload();
const toast = useToast();
const destinations = useDestinations();

const parent = ref(ROOT);
const files = ref<File[]>([]);
const importing = ref(false);
const folderInput = useTemplateRef('folderInput');

// The files the API reads (domain.FileTypes, minus the zip): a picked folder also holds what the import
// would skip (.obsidian…), and its zips, which the API skips among other files and would gray out the button.
const accept = '.zip,.md,image/*,.pdf,.ogg,.mp3,.wav,.mp4,.webm';
const kept = (file: File) => /\.(md|pdf|ogg|mp3|wav|mp4|webm)$/i.test(file.name) || file.type.startsWith('image/');

function addFolder(event: Event) {
  const input = event.target as HTMLInputElement;
  files.value = [...files.value, ...[...(input.files ?? [])].filter(kept)];
  input.value = ''; // The same folder can be picked again.
}

// A dropped folder reaches UFileUpload as an empty entry it rejects: its files are read here, by their path.
// The entries are taken before any await: the drop's items are gone after it.
const paths = new WeakMap<File, string>();
async function addDropped(event: DragEvent) {
  const entries = [...(event.dataTransfer?.items ?? [])].map((item) => item.webkitGetAsEntry());
  for (const entry of entries) if (entry?.isDirectory) files.value = [...files.value, ...(await read(entry))];
}

async function read(entry: FileSystemEntry): Promise<File[]> {
  if (entry.isFile) {
    const file = await new Promise<File>((resolve, reject) => (entry as FileSystemFileEntry).file(resolve, reject));
    paths.set(file, entry.fullPath.replace(/^\//, ''));
    return kept(file) ? [file] : [];
  }
  const reader = (entry as FileSystemDirectoryEntry).createReader();
  const children: FileSystemEntry[] = [];
  // readEntries gives a folder in batches (100 in Chrome), then an empty one.
  for (;;) {
    const batch = await new Promise<FileSystemEntry[]>((resolve, reject) => reader.readEntries(resolve, reject));
    if (!batch.length) break;
    children.push(...batch);
  }
  return (await Promise.all(children.map(read))).flat();
}

// A lone zip goes as it is; anything else as a form, each file named by its path, the folders made from it.
// A zip among other files would be skipped by the API: it goes alone.
const isZip = (file: File) => file.name.toLowerCase().endsWith('.zip');
const mixed = computed(() => files.value.length > 1 && files.value.some(isZip));

// Loose files are named by their name alone: two of the same name would be one note, the API refuses them.
const path = (file: File) => paths.get(file) || file.webkitRelativePath || file.name;
const duplicate = computed(() => files.value.map(path).find((name, i, names) => names.indexOf(name) !== i));

function body() {
  const [first] = files.value;
  if (files.value.length === 1 && first && isZip(first)) {
    return { body: first, headers: { 'Content-Type': 'application/zip' } };
  }
  const form = new FormData();
  for (const file of files.value) form.append('files', file, path(file));
  return { body: form };
}

// The bytes sent, then the server's work once they are all there (no byte to count: an indeterminate bar).
const sent = ref({ loaded: 0, total: 0 });
const sending = computed(() => sent.value.loaded < sent.value.total || !sent.value.total);
const progress = computed(() =>
  sending.value
    ? t('settings.importSending', {
        loaded: fileSize(sent.value.loaded, locale.value),
        total: fileSize(sent.value.total, locale.value),
      })
    : t('settings.importWorking'),
);
let stop: AbortController | undefined;
let lastDraw = 0;

async function submit() {
  importing.value = true;
  sent.value = { loaded: 0, total: 0 };
  stop = new AbortController();
  try {
    const result = await upload<ImportResult>('/api/import', {
      query: parent.value === ROOT ? {} : { parent: parent.value },
      ...body(),
      onProgress: (loaded, total) => {
        // The browser reports every few ms: a re-render of the dialog (its file list) each time slows a big import.
        const now = Date.now();
        if (loaded < total && now - lastDraw < 250) return;
        lastDraw = now;
        sent.value = { loaded, total };
      },
      signal: stop.signal,
      conflict: t('settings.importConflict'),
      tooLarge: t('settings.importTooLarge'),
    });
    toast.add({ title: t('settings.imported', { notes: result.notes, folders: result.folders }), color: 'success' });
    await useNuxtApp().callHook('note:changed');
    emit('close');
  } catch (error) {
    // The import is one transaction on the server: stopped, it leaves nothing behind.
    if (error instanceof UploadStopped)
      toast.add({
        title: t(error.stalled ? 'settings.importStalled' : 'settings.importCanceled', {
          seconds: UPLOAD_STALL / 1000,
        }),
        color: error.stalled ? 'error' : 'neutral',
      });
  } finally {
    importing.value = false;
    stop = undefined;
  }
}

// Cancel, the Escape key or a click outside stop the upload too, not only the dialog.
function close() {
  stop?.abort();
  emit('close');
}
</script>

<template>
  <UModal :title="$t('settings.import')" :close="false" @update:open="close">
    <template #body>
      <form id="import" class="flex flex-col gap-4" @submit.prevent="submit" @drop="addDropped">
        <UFormField :label="$t('settings.importInto')">
          <USelectMenu
            v-model="parent"
            :items="destinations"
            value-key="value"
            :filter-fields="['label', 'description']"
            class="w-full"
          />
        </UFormField>
        <UFileUpload
          v-model="files"
          multiple
          layout="list"
          :accept="accept"
          :icon="icons.import"
          :label="$t('settings.importFiles')"
          :description="$t('settings.importFilesDescription')"
          :file-image="false"
          :ui="{ files: 'max-h-48 overflow-y-auto' }"
        >
          <template #actions>
            <!-- .stop: a click in the zone opens the file picker. -->
            <UButton
              :label="$t('settings.importFolder')"
              :icon="icons.folder"
              color="neutral"
              variant="outline"
              size="sm"
              @click.stop="folderInput?.click()"
            />
          </template>
        </UFileUpload>
        <input ref="folderInput" type="file" webkitdirectory class="hidden" @change="addFolder" />
        <p v-if="mixed" class="text-sm text-error">{{ $t('settings.importZipAlone') }}</p>
        <p v-if="duplicate" class="text-sm text-error">{{ $t('settings.importDuplicate', { name: duplicate }) }}</p>
        <div v-if="importing" class="flex flex-col gap-1.5" role="status">
          <UProgress
            :model-value="sending && sent.total ? sent.loaded : null"
            :max="sent.total || 100"
            size="sm"
            :aria-label="progress"
          />
          <p class="text-xs text-muted">{{ progress }}</p>
        </div>
      </form>
    </template>
    <template #footer>
      <div class="flex w-full justify-end gap-2">
        <UButton :label="$t('common.cancel')" color="neutral" variant="ghost" @click="close" />
        <UButton
          type="submit"
          form="import"
          :label="$t('settings.import')"
          :loading="importing"
          :disabled="!files.length || mixed || !!duplicate"
        />
      </div>
    </template>
  </UModal>
</template>
