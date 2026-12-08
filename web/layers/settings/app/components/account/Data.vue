<script setup lang="ts">
const { icons } = useIcons();
// The API sends account.json as an attachment: a plain link downloads it.
const exportURL = `${useRuntimeConfig().public.apiBase}/api/me/export`;
</script>

<template>
  <section>
    <h2 class="mb-1 text-sm font-semibold">{{ $t('account.data') }}</h2>
    <!-- TODO: not a SettingsRow, which needs a title and a description (the h2 above is the title here), to check (#326). -->
    <div class="flex flex-wrap items-center gap-4 py-3">
      <p class="min-w-0 flex-1 basis-48 text-xs text-muted">{{ $t('account.dataDescription') }}</p>
      <UButton
        :label="$t('account.exportData')"
        :ui="{ label: 'max-sm:sr-only' }"
        :icon="icons.export"
        color="neutral"
        variant="outline"
        :href="exportURL"
        download
      />
    </div>
  </section>
</template>
