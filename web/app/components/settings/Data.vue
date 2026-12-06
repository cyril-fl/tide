<script setup lang="ts">
import type { NoteFile, NoteStats } from '~/types/items';

const { icons } = useIcons();
const { t, locale } = useI18n();
const api = useApi();
const toast = useToast();
const patchMe = usePatchMe();
const { data: me } = useMe();
const { has } = usePlan();
const { confirm, importNotes } = useDialogs();
const apiBase = useRuntimeConfig().public.apiBase;
// The API sends the zip as an attachment: a plain link downloads it.
const exportURL = `${apiBase}/api/export`;

// 0 never purges; a retention set by hand elsewhere stays in the list.
const retentions = computed(() =>
  [...new Set([0, 7, 30, 90, 365, me.value?.trash_retention_days ?? 30])]
    .sort((a, b) => a - b)
    .map((n) => ({ label: n ? t('settings.retentionDays', n) : t('settings.retentionNever'), value: n })),
);

async function changeRetention(next: number) {
  await patchMe({ trash_retention_days: next });
}

// This device's, not the account's: kept in localStorage, the preload reads it at the next start.
const offlineNotes = useOfflineNotes();
const offlineChoices = computed(() =>
  offlineNoteChoices.map((n) => ({
    label: n ? t('settings.offlineNotesCount', n) : t('settings.offlineNotesOff'),
    value: n,
  })),
);

// Read only where the section shows, which alone mounts this component.
const { data: files } = useLazyAsyncData('files', () => api<NoteFile[]>('/api/files'));
const { data: stats } = useLazyAsyncData('note-stats', () => api<NoteStats>('/api/me/stats'));
const used = computed(() => (files.value ?? []).reduce((sum, file) => sum + file.size, 0));
// The bar splits the notes' bytes in the base and the files' in Silo.
const total = computed(() => (stats.value?.size ?? 0) + used.value);
// The kinds the account has, each with its share of the bar, as Apple's storage splits it.
const kinds = computed(() =>
  fileKinds
    .map((kind) => ({
      kind,
      files: (files.value ?? []).filter((file) => fileKind(file.content_type) === kind),
    }))
    .map(({ kind, files }) => ({ kind, count: files.length, size: files.reduce((sum, file) => sum + file.size, 0) }))
    .filter(({ size }) => size),
);
const kindStyles = {
  images: { color: 'bg-primary', icon: icons.image },
  documents: { color: 'bg-info', icon: icons.fileDocument },
  audio: { color: 'bg-warning', icon: icons.fileAudio },
  video: { color: 'bg-success', icon: icons.fileVideo },
} as const;
// The list, the Pro mode's, a page at a time: an account of photos keeps hundreds.
const filesPerPage = 20;
const filesPage = ref(1);
// The image shown under its row, like a snippet's text.
const openFile = ref<string>();
// The labels under the bar are tabs, the Pro mode's: the notes show nothing, a kind its files.
const storageTab = ref<'notes' | FileKind>('notes');
watch(storageTab, () => (filesPage.value = 1));
const storageTabs = computed(() => [
  {
    id: 'notes' as const,
    label: t('common.notes'),
    color: 'bg-inverted',
    count: stats.value?.notes ?? 0,
    size: stats.value?.size ?? 0,
  },
  ...kinds.value.map(({ kind, count, size }) => ({
    id: kind,
    label: t(`settings.fileKinds.${kind}`),
    color: kindStyles[kind].color,
    count,
    size,
  })),
]);
const tabFiles = computed(() =>
  has('storageFiles') && storageTab.value !== 'notes'
    ? (files.value ?? []).filter((file) => fileKind(file.content_type) === storageTab.value)
    : [],
);
const pagedFiles = computed(() =>
  tabFiles.value.slice((filesPage.value - 1) * filesPerPage, filesPage.value * filesPerPage),
);

async function deleteData() {
  const confirmed = await confirm({
    title: t('settings.deleteData'),
    description: t('settings.deleteDataConfirm'),
    action: t('settings.deleteData'),
    expected: me.value?.name,
  });
  if (!confirmed) return;
  await api('/api/me/data', { method: 'DELETE', timeout: API_SLOW });
  toast.add({ title: t('settings.dataDeleted'), color: 'success' });
  await useNuxtApp().callHook('note:changed');
}
</script>

<template>
  <section>
    <SettingsHeading id="data" />
    <ul class="divide-y divide-default rounded-lg border border-default">
      <li class="flex flex-wrap items-center gap-4 px-4 py-3">
        <div class="flex-1 basis-48">
          <p class="text-sm">{{ $t('settings.export') }}</p>
          <p class="text-xs text-muted">{{ $t('settings.exportDescription') }}</p>
        </div>
        <UButton
          :label="$t('settings.export')"
          :ui="{ label: 'max-sm:sr-only' }"
          :icon="icons.export"
          color="neutral"
          variant="outline"
          :href="exportURL"
          download
        />
      </li>
      <li class="flex flex-wrap items-center gap-4 px-4 py-3">
        <div class="flex-1 basis-48">
          <p class="text-sm">{{ $t('settings.import') }}</p>
          <p class="text-xs text-muted">{{ $t('settings.importDescription') }}</p>
        </div>
        <UButton
          :label="$t('settings.import')"
          :ui="{ label: 'max-sm:sr-only' }"
          :icon="icons.import"
          color="neutral"
          variant="outline"
          @click="importNotes()"
        />
      </li>
      <li class="flex flex-wrap items-center gap-4 px-4 py-3">
        <div class="flex-1 basis-48">
          <p class="text-sm">{{ $t('settings.retention') }}</p>
          <p class="text-xs text-muted">{{ $t('settings.retentionDescription') }}</p>
        </div>
        <USelectMenu
          :model-value="me?.trash_retention_days"
          :items="retentions"
          value-key="value"
          :search-input="false"
          :aria-label="$t('settings.retention')"
          class="w-56"
          @update:model-value="changeRetention"
        />
      </li>
      <li class="flex flex-wrap items-center gap-4 px-4 py-3">
        <div class="flex-1 basis-48">
          <p class="text-sm">{{ $t('settings.offlineNotes') }}</p>
          <p class="text-xs text-muted">{{ $t('settings.offlineNotesDescription') }}</p>
        </div>
        <USelectMenu
          v-model="offlineNotes"
          :items="offlineChoices"
          value-key="value"
          :search-input="false"
          :aria-label="$t('settings.offlineNotes')"
          class="w-56"
        />
      </li>
    </ul>
    <h3 class="mt-6 mb-2 text-xs font-medium text-muted">{{ $t('settings.sections.storage') }}</h3>
    <div class="rounded-lg border border-default">
      <div v-if="files && stats" class="space-y-3 px-4 py-3" :class="{ 'border-b border-default': pagedFiles.length }">
        <p class="text-sm">
          {{ $t('settings.storageUsed', { size: fileSize(total, locale) }) }}
        </p>
        <div class="flex h-3 gap-0.5 overflow-hidden rounded-full bg-elevated">
          <div v-if="stats.size" class="bg-inverted" :style="{ width: `${(stats.size / total) * 100}%` }" />
          <div
            v-for="{ kind, size } in kinds"
            :key="kind"
            :class="kindStyles[kind].color"
            :style="{ width: `${(size / total) * 100}%` }"
          />
        </div>
        <div class="flex flex-wrap gap-x-2 gap-y-1 text-xs" :role="has('storageFiles') ? 'tablist' : undefined">
          <component
            :is="has('storageFiles') ? 'button' : 'span'"
            v-for="tab in storageTabs"
            :key="tab.id"
            :type="has('storageFiles') ? 'button' : undefined"
            :role="has('storageFiles') ? 'tab' : undefined"
            :aria-selected="has('storageFiles') ? storageTab === tab.id : undefined"
            class="flex items-center gap-1.5 rounded-md px-1.5 py-0.5"
            :class="{
              'hover:bg-elevated/50': has('storageFiles'),
              'bg-elevated': has('storageFiles') && storageTab === tab.id,
            }"
            @click="has('storageFiles') && (storageTab = tab.id)"
          >
            <span class="size-2 rounded-full" :class="tab.color" />
            {{ tab.label }}
            <span class="text-muted">{{ tab.count }} · {{ fileSize(tab.size, locale) }}</span>
          </component>
        </div>
      </div>
      <p v-if="files && !files.length" class="px-4 pb-3 text-xs text-muted">
        {{ $t('settings.storageEmpty') }}
      </p>
      <ul v-if="pagedFiles.length" class="divide-y divide-default">
        <li v-for="file in pagedFiles" :key="file.id">
          <component
            :is="fileKind(file.content_type) === 'images' ? 'button' : 'div'"
            :type="fileKind(file.content_type) === 'images' ? 'button' : undefined"
            :aria-expanded="fileKind(file.content_type) === 'images' ? openFile === file.id : undefined"
            class="flex w-full items-center gap-3 px-4 py-2 text-start"
            :class="{ 'transition-colors hover:bg-elevated/50': fileKind(file.content_type) === 'images' }"
            @click="fileKind(file.content_type) === 'images' && (openFile = openFile === file.id ? undefined : file.id)"
          >
            <UIcon
              :name="kindStyles[fileKind(file.content_type)].icon"
              class="size-4 shrink-0"
              :class="openFile === file.id ? 'text-primary' : 'text-muted'"
            />
            <p class="min-w-0 flex-1 truncate text-sm">{{ file.name || $t('settings.unnamedFile') }}</p>
            <span class="shrink-0 text-xs text-muted">{{ fileSize(file.size, locale) }}</span>
          </component>
          <div v-if="openFile === file.id" class="flex justify-center border-t border-default bg-elevated/25 p-3">
            <img
              :src="imageSrc(`/api/files/${file.id}`, apiBase)"
              :alt="file.name"
              class="max-h-80 rounded-md object-contain"
            />
          </div>
        </li>
      </ul>
      <div v-if="tabFiles.length > filesPerPage" class="flex justify-center border-t border-default px-4 py-2">
        <UPagination v-model:page="filesPage" :total="tabFiles.length" :items-per-page="filesPerPage" size="sm" />
      </div>
    </div>
    <!-- Each section keeps what cannot be undone at its bottom, apart. -->
    <h3 class="mt-6 mb-2 text-xs font-medium text-error">{{ $t('settings.danger') }}</h3>
    <div class="flex flex-wrap items-center gap-4 rounded-lg border border-error/25 bg-error/5 px-4 py-3">
      <div class="flex-1 basis-48">
        <p class="text-sm">{{ $t('settings.deleteData') }}</p>
        <p class="text-xs text-muted">{{ $t('settings.deleteDataDescription') }}</p>
      </div>
      <UButton :label="$t('common.delete')" color="error" variant="ghost" :disabled="!me" @click="deleteData" />
    </div>
  </section>
</template>
