<script setup lang="ts">
import type { User } from '~/types/items';

const { icons } = useIcons();
const { t } = useI18n();
const patchMe = usePatchMe();
const { data: me } = useMe();
const { has } = usePlan();

// The layout applies the theme of me, and saves the mode to the account whenever it changes.
const colorMode = useColorMode();
const { sections: sidebar } = useSidebarSections();
const sidebarSections = computed(() =>
  sidebar.value.filter(
    (s) => (s.id !== 'savedSearches' || has('savedSearches')) && (s.id !== 'open' || has('splitView')),
  ),
);
const modes = computed(() => [
  { label: t('settings.modeSystem'), value: 'system', icon: icons.systemMode },
  { label: t('settings.modeLight'), value: 'light', icon: icons.lightMode },
  { label: t('settings.modeDark'), value: 'dark', icon: icons.darkMode },
]);

async function changeTheme(next: string) {
  await patchMe({ theme: next });
}

// As domain.NeighborsLimits: 0 shows them all.
const neighborsLimits = computed(() =>
  [20, 50, 100, 0].map((n) => ({ label: n ? String(n) : t('settings.neighborsAll'), value: n })),
);

async function changeNeighborsLimit(next: number) {
  await patchMe({ neighbors_limit: next });
}

async function changeNotePreviews(next: boolean) {
  await patchMe({ note_previews: next });
}

// The lines of the graph's hovered square: at all, and which ones.
async function changeGraph(
  body: Partial<Pick<User, 'graph_links' | 'graph_note_links' | 'graph_tag_links' | 'graph_tags'>>,
) {
  await patchMe(body);
}
</script>

<template>
  <section>
    <SettingsHeading id="appearance" />
    <ul class="divide-y divide-default rounded-lg border border-default">
      <li class="px-4 py-3">
        <p class="text-sm">{{ $t('settings.theme') }}</p>
        <p class="mb-3 text-xs text-muted">{{ $t('settings.themeDescription') }}</p>
        <div class="grid grid-cols-[repeat(auto-fill,minmax(10rem,1fr))] gap-3">
          <ThemePreview
            v-for="theme in themes"
            :key="theme.id"
            :theme="theme"
            :active="me?.theme === theme.id"
            @click="changeTheme(theme.id)"
          />
        </div>
      </li>
      <li class="px-4 py-3">
        <p class="text-sm">{{ $t('settings.sidebar.title') }}</p>
        <p class="text-xs text-muted">{{ $t('settings.sidebar.description') }}</p>
        <ul class="mt-3 divide-y divide-default border-default pl-4">
          <SidebarSectionRow v-for="section in sidebarSections" :key="section.id" :section="section" />
        </ul>
      </li>
      <li class="flex flex-wrap items-center gap-4 px-4 py-3">
        <div class="flex-1 basis-48">
          <p class="text-sm">{{ $t('settings.mode') }}</p>
          <p class="text-xs text-muted">{{ $t('settings.modeDescription') }}</p>
        </div>
        <UTabs
          v-model="colorMode.preference"
          :items="modes"
          :content="false"
          size="sm"
          :ui="{ label: 'max-sm:sr-only' }"
          :aria-label="$t('settings.mode')"
        />
      </li>
      <li class="flex flex-wrap items-center gap-4 px-4 py-3">
        <div class="flex-1 basis-48">
          <p class="text-sm">{{ $t('settings.neighbors') }}</p>
          <p class="text-xs text-muted">{{ $t('settings.neighborsDescription') }}</p>
        </div>
        <USelectMenu
          :model-value="me?.neighbors_limit"
          :items="neighborsLimits"
          value-key="value"
          :search-input="false"
          :aria-label="$t('settings.neighbors')"
          class="w-56"
          @update:model-value="changeNeighborsLimit"
        />
      </li>
      <li v-if="has('notePreviews')" class="flex flex-wrap items-center gap-4 px-4 py-3">
        <div class="flex-1 basis-48">
          <p class="text-sm">{{ $t('settings.notePreviews') }}</p>
          <p class="text-xs text-muted">{{ $t('settings.notePreviewsDescription') }}</p>
        </div>
        <USwitch
          :model-value="me?.note_previews"
          :aria-label="$t('settings.notePreviews')"
          @update:model-value="changeNotePreviews"
        />
      </li>
    </ul>
    <template v-if="has('graphLinks')">
      <h3 class="mt-6 mb-2 text-xs font-medium text-muted">{{ $t('common.graph') }}</h3>
      <!-- The kinds of lines, under the main switch: a line shows when both are on. -->
      <ul class="divide-y divide-default rounded-lg border border-default">
        <li v-if="has('graphTags')" class="flex flex-wrap items-center gap-4 py-3 px-4">
          <div class="flex-1 basis-48">
            <p class="text-sm">{{ $t('settings.graphTags') }}</p>
            <p class="text-xs text-muted">{{ $t('settings.graphTagsDescription') }}</p>
          </div>
          <USwitch
            :model-value="me?.graph_tags"
            :aria-label="$t('settings.graphTags')"
            @update:model-value="(next: boolean) => changeGraph({ graph_tags: next })"
          />
        </li>
        <li class="flex flex-wrap items-center gap-4 py-3 px-4">
          <div class="flex-1 basis-48">
            <p class="text-sm">{{ $t('settings.graphLinks') }}</p>
            <p class="text-xs text-muted">{{ $t('settings.graphLinksDescription') }}</p>
          </div>
          <USwitch
            :model-value="me?.graph_links"
            :aria-label="$t('settings.graphLinks')"
            @update:model-value="(next: boolean) => changeGraph({ graph_links: next })"
          />
        </li>
        <li class="flex flex-wrap items-center gap-4 py-3 ps-8 pe-4">
          <div class="flex-1 basis-48">
            <p class="text-sm">{{ $t('settings.graphNoteLinks') }}</p>
            <p class="text-xs text-muted">{{ $t('settings.graphNoteLinksDescription') }}</p>
          </div>
          <USwitch
            :model-value="me?.graph_note_links"
            :disabled="!me?.graph_links"
            :aria-label="$t('settings.graphNoteLinks')"
            @update:model-value="(next: boolean) => changeGraph({ graph_note_links: next })"
          />
        </li>
        <li class="flex flex-wrap items-center gap-4 py-3 ps-8 pe-4">
          <div class="flex-1 basis-48">
            <p class="text-sm">{{ $t('settings.graphTagLinks') }}</p>
            <p class="text-xs text-muted">{{ $t('settings.graphTagLinksDescription') }}</p>
          </div>
          <USwitch
            :model-value="me?.graph_tag_links"
            :disabled="!me?.graph_links"
            :aria-label="$t('settings.graphTagLinks')"
            @update:model-value="(next: boolean) => changeGraph({ graph_tag_links: next })"
          />
        </li>
      </ul>
    </template>
  </section>
</template>
