<script setup lang="ts">
import type { Neighbors } from '~/types/items';

const { icons } = useIcons();
const states = branchStates;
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
    { title: t('related.sameTags'), notes: data.value?.neighbors ?? [] },
  ].filter((section) => section.notes.length),
);

// The notes sharing a tag beyond the account's limit (neighbors_limit): counted, and found on the pages of the tags.
const others = computed(() => (data.value ? data.value.neighbors_total - data.value.neighbors.length : 0));
// The family of forks, as a tree, shown with a fork or a merge to undo; the note itself is not counted.
const family = computed(() =>
  data.value && (data.value.family.length > 1 || data.value.merged) ? data.value.family : [],
);
// The note open when it is a fork: its merge and rebase in the header of its tree, the section open, as the bar above
// the footer used to show it.
const self = computed(() => family.value.find((branch) => branch.id === props.noteId && branch.fork));
const actions = inject(branchActions, undefined);
const open = ref(!!props.panel);
watch(self, (fork) => fork && (open.value = true), { immediate: true });
const branchButtons = computed(() => [
  { label: 'fork.rebaseShort', icon: icons.rebase, run: () => actions?.rebase() },
  { label: 'fork.mergeShort', icon: icons.merge, run: () => actions?.mergeIn(props.noteId) },
]);
const total = computed(
  () =>
    sections.value.reduce((sum, section) => sum + section.notes.length, 0) +
    others.value +
    Math.max(0, family.value.length - 1),
);
</script>

<template>
  <UCollapsible v-if="sections.length || family.length || (panel && data)" v-model:open="open">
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
        v-if="!sections.length && !family.length"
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
          <div v-if="family.length">
            <h2 class="mb-2 flex items-center gap-1 text-xs font-medium text-muted">
              {{ $t('related.forks') }}
              <UTooltip :ui="{ content: 'h-auto py-2' }">
                <!-- off-grid: the (i) as small as the text-xs label it follows -->
                <UIcon :name="icons.calloutNote" class="size-3" :aria-label="$t('fork.legend')" />
                <template #content>
                  <ul class="space-y-1 text-xs">
                    <li v-for="state in states" :key="state.key" class="flex items-center gap-2">
                      <span class="size-2 shrink-0 rounded-full" :class="state.dot" />{{ $t(state.label) }}
                    </li>
                  </ul>
                </template>
              </UTooltip>
              <span v-if="self && actions" class="ml-auto flex">
                <UTooltip v-for="action in branchButtons" :key="action.label" :text="$t(action.label)">
                  <UButton
                    :icon="action.icon"
                    :aria-label="$t(action.label)"
                    color="neutral"
                    variant="ghost"
                    size="xs"
                    @click="action.run()"
                  />
                </UTooltip>
              </span>
            </h2>
            <BranchTree :note-id="noteId" :family="family" :merged="data?.merged" />
          </div>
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
