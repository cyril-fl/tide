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
      <li class="px-4 py-2">
        <p class="text-sm">{{ $t('settings.theme') }}</p>
        <p class="mb-2 text-xs text-muted">{{ $t('settings.themeDescription') }}</p>
        <div class="grid grid-cols-[repeat(auto-fill,minmax(10rem,1fr))] gap-2">
          <ThemePreview
            v-for="theme in themes"
            :key="theme.id"
            :theme="theme"
            :active="me?.theme === theme.id"
            @click="changeTheme(theme.id)"
          />
        </div>
      </li>
      <li class="px-4 py-2">
        <p class="text-sm">{{ $t('settings.sidebar.title') }}</p>
        <p class="text-xs text-muted">{{ $t('settings.sidebar.description') }}</p>
        <ul class="mt-2 divide-y divide-default border-default pl-4">
          <SidebarSectionRow v-for="section in sidebarSections" :key="section.id" :section="section" />
        </ul>
      </li>
      <SettingsRow name="settings.mode">
        <UTabs
          v-model="colorMode.preference"
          :items="modes"
          :content="false"
          size="sm"
          :ui="{ label: 'max-sm:sr-only' }"
          :aria-label="$t('settings.mode')"
        />
      </SettingsRow>
      <SettingsRow name="settings.neighbors">
        <USelectMenu
          :model-value="me?.neighbors_limit"
          :items="neighborsLimits"
          value-key="value"
          :search-input="false"
          :aria-label="$t('settings.neighbors')"
          class="w-56"
          @update:model-value="changeNeighborsLimit"
        />
      </SettingsRow>
      <SettingsRow v-if="has('notePreviews')" name="settings.notePreviews">
        <USwitch
          :model-value="me?.note_previews"
          :aria-label="$t('settings.notePreviews')"
          @update:model-value="changeNotePreviews"
        />
      </SettingsRow>
    </ul>
    <template v-if="has('graphLinks')">
      <h3 class="mt-6 mb-2 text-xs font-medium text-muted">{{ $t('common.graph') }}</h3>
      <!-- The kinds of lines, under the main switch: a line shows when both are on. -->
      <ul class="divide-y divide-default rounded-lg border border-default">
        <SettingsRow v-if="has('graphTags')" name="settings.graphTags">
          <USwitch
            :model-value="me?.graph_tags"
            :aria-label="$t('settings.graphTags')"
            @update:model-value="(next: boolean) => changeGraph({ graph_tags: next })"
          />
        </SettingsRow>
        <SettingsRow name="settings.graphLinks">
          <USwitch
            :model-value="me?.graph_links"
            :aria-label="$t('settings.graphLinks')"
            @update:model-value="(next: boolean) => changeGraph({ graph_links: next })"
          />
        </SettingsRow>
        <SettingsRow name="settings.graphNoteLinks" class="ps-8">
          <USwitch
            :model-value="me?.graph_note_links"
            :disabled="!me?.graph_links"
            :aria-label="$t('settings.graphNoteLinks')"
            @update:model-value="(next: boolean) => changeGraph({ graph_note_links: next })"
          />
        </SettingsRow>
        <SettingsRow name="settings.graphTagLinks" class="ps-8">
          <USwitch
            :model-value="me?.graph_tag_links"
            :disabled="!me?.graph_links"
            :aria-label="$t('settings.graphTagLinks')"
            @update:model-value="(next: boolean) => changeGraph({ graph_tag_links: next })"
          />
        </SettingsRow>
      </ul>
    </template>
  </section>
</template>
