<script setup lang="ts">
import type { Editor } from '@tiptap/vue-3';

// The toolbar's table button: a grid, as in an office suite, picks its columns and rows. The first row is the header
// markdown needs.
const props = defineProps<{ editor: Editor }>();

const { icons } = useIcons();
const { t } = useI18n();

const size = 8;
const open = ref(false);
const over = ref({ cols: 0, rows: 0 });

function insert(cols: number, rows: number) {
  open.value = false;
  props.editor.chain().focus().insertTable({ rows, cols, withHeaderRow: true }).run();
}
</script>

<template>
  <UPopover v-model:open="open" @update:open="over = { cols: 0, rows: 0 }">
    <UTooltip :text="t('note.table')">
      <UButton :icon="icons.table" color="neutral" variant="ghost" size="sm" :aria-label="t('note.table')" />
    </UTooltip>
    <template #content>
      <div class="p-2" @mouseleave="over = { cols: 0, rows: 0 }">
        <div class="grid grid-cols-8 gap-1">
          <template v-for="row in size" :key="row">
            <!-- A tap picks too: a touch screen has no hover. -->
            <button
              v-for="col in size"
              :key="col"
              type="button"
              :aria-label="t('note.tableSize', { cols: col, rows: row })"
              class="size-5 rounded-sm border"
              :class="
                col <= over.cols && row <= over.rows ? 'border-primary bg-primary/20' : 'border-default bg-elevated/50'
              "
              @pointerenter="over = { cols: col, rows: row }"
              @click="insert(col, row)"
            />
          </template>
        </div>
        <p class="mt-2 text-center text-sm text-muted">
          {{ over.cols ? t('note.tableSize', { cols: over.cols, rows: over.rows }) : t('note.table') }}
        </p>
      </div>
    </template>
  </UPopover>
</template>
