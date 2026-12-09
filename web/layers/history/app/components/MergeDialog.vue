<script setup lang="ts">
import type { LineChange } from '~/types/items';

// Before a fork is merged into the note open, like a merge request: what the note's text becomes, and whether the
// fork goes to the trash after it. remember: the choice made the account's after_merge, the dialog no longer shown.
// changes: the note's text to the merged one, from POST /api/diff before opening, so it opens with them.
const props = defineProps<{ fork: string; changes: LineChange[]; trash: boolean }>();
const emit = defineEmits<{ close: [choice?: { trash: boolean; remember: boolean }] }>();

const trash = ref(props.trash);
const remember = ref(false);
const { has } = usePlan();
const changed = computed(() => props.changes.some((change) => change.kind !== 'same'));
</script>

<template>
  <AppDialog
    :title="$t('fork.dialogTitle', { fork })"
    :description="has('noteHistory') ? $t('fork.dialogDescription') : undefined"
    wide
    :ui="{ wrapper: 'min-w-0', title: 'truncate' }"
    @close="emit('close')"
  >
    <template #body>
      <p class="mb-2 text-xs font-medium text-muted">{{ $t('fork.preview') }}</p>
      <div v-if="changed" class="max-h-[50vh] overflow-y-auto rounded-md border border-muted p-2 text-sm">
        <component
          :is="{ same: 'span', removed: 'del', added: 'ins' }[change.kind]"
          v-for="(change, index) in changes"
          :key="index"
          class="block whitespace-pre-wrap"
          :class="
            { same: 'text-muted', removed: 'bg-error/10 text-error', added: 'bg-success/10 text-success' }[change.kind]
          "
          >{{ change.lines.join('\n') }}</component
        >
      </div>
      <p v-else class="text-sm text-muted">{{ $t('fork.noChange') }}</p>
      <div class="mt-4 space-y-2">
        <UCheckbox v-model="trash" :label="$t('fork.trash')" />
        <UCheckbox v-model="remember" :label="$t('fork.remember')" />
      </div>
    </template>
    <template #actions>
      <UButton :label="$t('fork.confirm')" @click="emit('close', { trash, remember })" />
    </template>
  </AppDialog>
</template>
