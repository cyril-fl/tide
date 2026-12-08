<script setup lang="ts">
import type { BrokenLink } from '~/types/items';

const { icons } = useIcons();
const { t } = useI18n();
const api = useApi();
const patchMe = usePatchMe();
const { data: me } = useMe();
const { has } = usePlan();
const { addSavedSearch } = useSavedSearches();

// As domain.AfterMerges.
const afterMerges = computed(() =>
  ['ask', 'delete', 'keep'].map((value) => ({
    label: t(`settings.afterMerge${value[0]!.toUpperCase()}${value.slice(1)}`),
    value,
  })),
);

async function changeAfterMerge(next: string) {
  await patchMe({ after_merge: next });
}

const destinations = useDestinations();
async function changeQuickNoteFolder(next: string) {
  await patchMe({ quick_note_folder: next === ROOT ? '' : next });
}

// Read only where the section shows (it is mounted only then), and with the feature: it opens every note of the account.
const showLinks = computed(() => has('brokenLinks'));
// A key per state: a plan without the feature would hand over its null.
const { data: brokenLinks } = useLazyAsyncData(
  () => (showLinks.value ? 'broken-links' : 'broken-links-hidden'),
  () => (showLinks.value ? api<BrokenLink[]>('/api/links/broken') : Promise.resolve(null)),
);
const linkColors = { unresolved: 'warning', ambiguous: 'info', missing: 'error', file: 'error' } as const;
</script>

<template>
  <section>
    <SettingsHeading id="content" />
    <ul class="divide-y divide-default rounded-lg border border-default">
      <SettingsRow name="settings.afterMerge">
        <USelectMenu
          :model-value="me?.after_merge"
          :items="afterMerges"
          value-key="value"
          :search-input="false"
          :aria-label="$t('settings.afterMerge')"
          class="w-56"
          @update:model-value="changeAfterMerge"
        />
      </SettingsRow>
      <SettingsRow name="settings.quickNoteFolder">
        <USelectMenu
          :model-value="me?.quick_note_folder || ROOT"
          :items="destinations"
          value-key="value"
          :filter-fields="['label', 'description']"
          :aria-label="$t('settings.quickNoteFolder')"
          class="w-56"
          @update:model-value="changeQuickNoteFolder"
        />
      </SettingsRow>
    </ul>
    <SettingsSnippets class="mt-2" />
    <SettingsSnippets v-if="has('skills')" kind="skills" class="mt-2" />
    <template v-if="has('savedSearches')">
      <SettingsList
        name="settings.savedSearches"
        :empty="$t('settings.savedSearchesEmpty')"
        :items="me?.saved_searches ?? []"
        :key-of="(search) => search.id"
        :loaded="!!me"
        class="mt-2"
        @add="addSavedSearch()"
      >
        <template #item="{ item: search }">
          <SavedSearchSettingsRow :search="search" />
        </template>
      </SettingsList>
    </template>
    <template v-if="showLinks">
      <h3 class="mt-6 text-xs font-medium text-muted">{{ $t('settings.sections.links') }}</h3>
      <p class="mb-2 text-xs text-muted">{{ $t('settings.sections.linksDescription') }}</p>
      <ul class="divide-y divide-default rounded-lg border border-default">
        <li v-for="(link, index) in brokenLinks" :key="index">
          <NuxtLink :to="`/notes/${link.note_id}`" class="flex items-center gap-2 px-4 py-2 hover:bg-elevated/50">
            <UIcon :name="icons.note" class="size-4 shrink-0 text-muted" />
            <div class="min-w-0 flex-1">
              <p class="truncate text-sm">{{ link.target }}</p>
              <p class="truncate text-xs text-muted">{{ link.note_path }}</p>
            </div>
            <UBadge :label="$t(`settings.linkKinds.${link.kind}`)" :color="linkColors[link.kind]" variant="subtle" />
          </NuxtLink>
        </li>
        <li v-if="brokenLinks && !brokenLinks.length" class="px-4 py-2 text-xs text-muted">
          {{ $t('settings.linksEmpty') }}
        </li>
      </ul>
    </template>
  </section>
</template>
