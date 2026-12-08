<script setup lang="ts">
// A value to hand over (token, invitation link, new password): read-only, with its copy button.
defineProps<{ value: string; label: string; action: string; copied: string }>();

const { icons } = useIcons();
const copy = useCopy();
</script>

<template>
  <UInput :model-value="value" readonly size="sm" class="min-w-0 flex-1 basis-64" :aria-label="label">
    <template #trailing>
      <UButton
        :icon="icons.copy"
        :aria-label="action"
        color="neutral"
        variant="link"
        size="sm"
        @click="copy(value, copied)"
      />
    </template>
  </UInput>
</template>
