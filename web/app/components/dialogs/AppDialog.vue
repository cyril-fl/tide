<script setup lang="ts">
// Every dialog's frame: a title, a content, the actions at the bottom right after Cancel. Two widths only: sm (a
// question or a field) or wide (rich content); a palette is not a dialog (paletteSize). Other UModal props pass through.
const props = defineProps<{
  title: string;
  description?: string;
  wide?: boolean;
  // Cancel's label; noCancel for none (the conflict to resolve has no way out). Not one string | false prop: Vue
  // casts an absent prop with false in its type to false.
  cancel?: string;
  noCancel?: boolean;
  ui?: Record<string, string | undefined>;
}>();
const emit = defineEmits<{ close: [] }>();
const slots = defineSlots<{ body?: () => unknown; aside?: () => unknown; actions?: () => unknown }>();
</script>

<template>
  <UModal
    :title="title"
    :description="description"
    :close="false"
    :ui="{ content: wide ? 'max-w-2xl' : undefined, ...props.ui }"
    @update:open="(open: boolean) => open || emit('close')"
  >
    <template v-if="slots.body" #body>
      <slot name="body" />
    </template>
    <template #footer>
      <div class="flex w-full flex-wrap items-center gap-2">
        <!-- On the left: what the actions act on (a count, a toggle). -->
        <div class="me-auto flex items-center gap-2">
          <slot name="aside" />
        </div>
        <UButton
          v-if="!noCancel"
          :label="cancel ?? $t('common.cancel')"
          color="neutral"
          variant="ghost"
          @click="emit('close')"
        />
        <slot name="actions" />
      </div>
    </template>
  </UModal>
</template>
