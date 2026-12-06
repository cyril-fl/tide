<script setup lang="ts">
import type { Neighbors } from '~/types/items';

const { icons } = useIcons();
const { t } = useI18n();

// panel: in the context panel, open, without the graph link: the mini graph below has its own, and shown even empty once read, like the history below.
const props = defineProps<{ noteId: string; panel?: boolean }>();

const { has } = usePlan();
const { data: neighbors, status } = useNeighbors(() => props.noteId);
// The related notes of the previous note until this one's come, rather than an empty section (#154).
const last = useState<Neighbors | null | undefined>('related-shown');
watch(neighbors, (value) => value && (last.value = value), { immediate: true });
const data = computed(() => neighbors.value ?? (status.value === 'error' ? undefined : last.value));

const sections = computed(() =>
  [
    { title: t('related.links'), notes: data.value?.links ?? [] },
    { title: t('related.backlinks'), notes: data.value?.backlinks ?? [] },
    { title: t('related.mentions'), notes: data.value?.mentions ?? [] },
    { title: t('related.original'), notes: data.value?.original ?? [] },
    { title: t('related.forks'), notes: data.value?.forks ?? [] },
    { title: t('related.sameTags'), notes: data.value?.neighbors ?? [] },
  ].filter((section) => section.notes.length),
);

// The notes sharing a tag beyond the account's limit (neighbors_limit): counted, and found on the pages of the tags.
const others = computed(() => (data.value ? data.value.neighbors_total - data.value.neighbors.length : 0));
const total = computed(() => sections.value.reduce((sum, section) => sum + section.notes.length, 0) + others.value);
</script>

<template>
  <UCollapsible v-if="sections.length || (panel && data)" :default-open="panel">
    <template #default="{ open }">
      <div class="flex items-center py-2">
        <UButton
          :label="$t('related.title', { total })"
          :trailing-icon="open ? icons.chevronDown : icons.chevronUp"
          color="neutral"
          variant="ghost"
          size="xs"
          class="-ml-2"
        />
        <NuxtLink
          v-if="has('graph') && !panel"
          :to="{ path: '/graph', query: { note: noteId } }"
          class="ml-auto text-xs text-primary"
          @click.stop
          >{{ $t('related.showGraph') }}</NuxtLink
        >
      </div>
    </template>
    <template #content>
      <UEmpty
        v-if="!sections.length"
        :icon="icons.link"
        :title="$t('related.emptyTitle')"
        :description="$t('related.emptyDescription')"
        size="xs"
        variant="naked"
        :ui="{ root: 'min-h-0 gap-0 p-2 sm:p-2 lg:p-2', header: 'gap-1', avatar: 'mb-0 size-6 text-sm' }"
        class="mb-4"
      />
      <ItemsMenu v-else :items="sections.flatMap((section) => section.notes)">
        <div class="max-h-[40vh] space-y-6 overflow-y-auto pb-4">
          <div v-for="section in sections" :key="section.title">
            <h2 class="mb-2 text-xs font-medium text-muted">{{ section.title }}</h2>
            <ItemList :items="section.notes" />
            <p v-if="others && section.notes === data?.neighbors" class="mt-2 text-xs text-muted">
              {{ $t('related.others', others) }}
              <NuxtLink v-for="tag in data.note.tags" :key="tag" :to="tagPath(tag)" class="mr-1 text-primary"
                >#{{ tag }}</NuxtLink
              >
            </p>
          </div>
        </div>
      </ItemsMenu>
    </template>
  </UCollapsible>
</template>
