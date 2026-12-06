<script setup lang="ts">
import type { BrokenLink } from '~/types/items';

const { icons } = useIcons();
const { t } = useI18n();
const api = useApi();
const patchMe = usePatchMe();
const { data: me } = useMe();
const { has } = usePlan();
const { addSavedSearch, addSavedGroup } = useSavedSearches();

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
      <li class="flex flex-wrap items-center gap-4 px-4 py-3">
        <div class="flex-1 basis-48">
          <p class="text-sm">{{ $t('settings.afterMerge') }}</p>
          <p class="text-xs text-muted">{{ $t('settings.afterMergeDescription') }}</p>
        </div>
        <USelectMenu
          :model-value="me?.after_merge"
          :items="afterMerges"
          value-key="value"
          :search-input="false"
          :aria-label="$t('settings.afterMerge')"
          class="w-56"
          @update:model-value="changeAfterMerge"
        />
      </li>
    </ul>
    <SettingsSnippets class="mt-3" />
    <SettingsSnippets v-if="has('skills')" kind="skills" class="mt-3" />
    <template v-if="has('savedSearches')">
      <ul class="mt-3 divide-y divide-default rounded-lg border border-default">
        <li class="flex flex-wrap items-center gap-4 px-4 py-3">
          <div class="flex-1 basis-48">
            <p class="text-sm">{{ $t('settings.savedSearches') }}</p>
            <p class="text-xs text-muted">{{ $t('settings.savedSearchesDescription') }}</p>
          </div>
          <UButton
            :label="$t('search.saved.add')"
            :ui="{ label: 'max-sm:sr-only' }"
            :icon="icons.noteAdd"
            color="neutral"
            variant="outline"
            :disabled="!me"
            @click="addSavedSearch()"
          />
          <UButton
            :label="$t('search.saved.addGroup')"
            :ui="{ label: 'max-sm:sr-only' }"
            :icon="icons.folderAdd"
            color="neutral"
            variant="outline"
            :disabled="!me"
            @click="addSavedGroup()"
          />
        </li>
        <SavedSearchSettingsRow v-for="search in me?.saved_searches" :key="search.id" :search="search" />
        <li v-if="me && !me.saved_searches.length" class="px-4 py-3 text-xs text-muted">
          {{ $t('settings.savedSearchesEmpty') }}
        </li>
      </ul>
    </template>
    <template v-if="showLinks">
      <h3 class="mt-6 text-xs font-medium text-muted">{{ $t('settings.sections.links') }}</h3>
      <p class="mb-2 text-xs text-muted">{{ $t('settings.sections.linksDescription') }}</p>
      <ul class="divide-y divide-default rounded-lg border border-default">
        <li v-for="(link, index) in brokenLinks" :key="index">
          <NuxtLink :to="`/notes/${link.note_id}`" class="flex items-center gap-3 px-4 py-2 hover:bg-elevated/50">
            <UIcon :name="icons.note" class="size-4 shrink-0 text-muted" />
            <div class="min-w-0 flex-1">
              <p class="truncate text-sm">{{ link.target }}</p>
              <p class="truncate text-xs text-muted">{{ link.note_path }}</p>
            </div>
            <UBadge :label="$t(`settings.linkKinds.${link.kind}`)" :color="linkColors[link.kind]" variant="subtle" />
          </NuxtLink>
        </li>
        <li v-if="brokenLinks && !brokenLinks.length" class="px-4 py-3 text-xs text-muted">
          {{ $t('settings.linksEmpty') }}
        </li>
      </ul>
    </template>
  </section>
</template>
