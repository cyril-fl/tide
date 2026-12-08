<script setup lang="ts">
// The footer of every page: the path on the left, one tag centred on the row, the page's tools (default slot) on the right.
// The tag tells the network when it fails, else the page's own status (the note's save); #above, a row over them.
type Tag = { label: string; icon: string; color: 'error' | 'warning' | 'neutral' };
const props = defineProps<{
  path?: string;
  crumbs?: { label: string; to?: string }[];
  status?: Tag | false;
}>();

const { icons } = useIcons();
const { t } = useI18n();
const online = useOnline();
const slow = useSlowNetwork();
// A failed save before the slow network: the call that failed also marks the network slow.
const tag = computed((): Tag | undefined => {
  if (!online.value) return { label: t('api.offline'), icon: icons.offline, color: 'warning' };
  if (props.status && props.status.color === 'error') return props.status;
  if (slow.value) return { label: t('api.slowNetwork'), icon: icons.slowNetwork, color: 'warning' };
  return props.status || undefined;
});
</script>

<template>
  <!-- Above a phone's home bar and clear of its rounded corners: the inset is 0 elsewhere. -->
  <footer class="shrink-0 border-t border-default px-4 pb-[env(safe-area-inset-bottom)] sm:px-8">
    <slot name="above" />
    <!-- Both sides share what the tag leaves, so it stays in the middle whatever their length. -->
    <div class="grid h-9 grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-center gap-2 text-xs text-muted">
      <PathNav :path="path" :crumbs="crumbs" class="col-start-1" />
      <!-- The icon alone on a phone, the label kept for screen readers. -->
      <UBadge
        v-if="tag"
        role="status"
        variant="subtle"
        size="sm"
        class="col-start-2"
        :ui="{ label: 'max-sm:sr-only' }"
        v-bind="tag"
      />
      <div class="col-start-3 flex min-w-0 items-center justify-end gap-2">
        <slot />
      </div>
    </div>
  </footer>
</template>
