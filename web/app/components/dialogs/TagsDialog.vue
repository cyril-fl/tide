<script setup lang="ts">
// The tags of several notes at once: only those they all have show, and only what is added or removed here is
// applied, so each note keeps its own tags. Locked notes are left as they were and counted in a toast.
const props = defineProps<{ notes: string[] }>();
const emit = defineEmits<{ close: [] }>();

const { t } = useI18n();
const api = useApi();
const toast = useToast();
const nuxtApp = useNuxtApp();
const { data: allTags } = useTags();

// A chip's id is the tag's name: the API tags notes by name, and a new tag has no id yet.
const common = ref<string[]>([]);
const chips = ref<{ id: string; state: 'keep' }[]>([]);
const created = ref<string[]>([]);
const busy = ref(false);
const options = computed(() =>
  [...allTags.value.map((tag) => tag.value), ...created.value].map((name) => ({ label: `#${name}`, value: name })),
);

const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase();
const tags = computed(() => chips.value.map((chip) => chip.id));
const added = computed(() => tags.value.filter((tag) => !common.value.some((c) => same(c, tag))));
const removed = computed(() => common.value.filter((tag) => !tags.value.some((c) => same(c, tag))));

onMounted(async () => {
  const byNote = await api<Record<string, string[]>>('/api/notes/tags', { method: 'POST', body: { ids: props.notes } });
  common.value = props.notes
    .map((id) => byNote[id] ?? [])
    .reduce((kept, next) => kept.filter((tag) => next.some((n) => same(n, tag))));
  chips.value = common.value.map((id) => ({ id, state: 'keep' }));
});

// A tag typed that does not exist yet.
function create(typed: string) {
  const tag = typed.trim().replace(/^#/, '');
  if (!tag || tags.value.some((c) => same(c, tag))) return;
  const known = options.value.find((o) => same(o.value, tag))?.value;
  if (!known) created.value.push(tag);
  chips.value.push({ id: known ?? tag, state: 'keep' });
}

async function save() {
  busy.value = true;
  try {
    const results = await api<{ error?: string }[]>('/api/notes/tags', {
      method: 'PATCH',
      body: { notes: props.notes, add: added.value, remove: removed.value },
      timeout: API_SLOW,
    });
    const skipped = results.filter((result) => result.error).length;
    if (skipped) toast.add({ title: t('tag.skipped', skipped), color: 'warning' });
    await nuxtApp.callHook('note:changed');
    emit('close');
  } catch {
    // The toast already told the user.
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <AppDialog :title="$t('tag.editTitle')" @close="emit('close')">
    <template #body>
      <form id="tags" class="flex flex-col gap-2" @submit.prevent="save">
        <p v-if="!chips.length" class="text-sm text-muted">{{ $t('tag.noneCommon') }}</p>
        <ChipPicker
          v-model="chips"
          :options="options"
          :looks="{ keep: { color: 'primary' } }"
          :next="{ keep: 'keep' }"
          initial="keep"
          kind="tag"
          keys="tag.chip"
          create-item
          autofocus
          :placeholder="$t('tag.addPlaceholder')"
          :aria-label="$t('tag.addPlaceholder')"
          @create="create"
        />
      </form>
    </template>
    <template #aside>
      <span class="text-sm text-muted">{{ $t('tag.count', notes.length) }}</span>
    </template>
    <template #actions>
      <UButton
        type="submit"
        form="tags"
        :label="$t('common.save')"
        :loading="busy"
        :disabled="!added.length && !removed.length"
      />
    </template>
  </AppDialog>
</template>
