<script setup lang="ts">
import { injectListboxRootContext } from 'reka-ui';

// Put in a palette row, tells when the row is highlighted (pointer or arrows) and when it goes: UDashboardSearch does
// not pass on its palette's highlight event, the listbox's context still says which row is highlighted.
const props = defineProps<{ current?: boolean }>();
const emit = defineEmits<{ peek: []; leave: [] }>();
const listbox = injectListboxRootContext();
const marker = useTemplateRef('marker');
const row = () => marker.value?.closest<HTMLElement>('[role="option"]');
// The list opens on the account's theme, not on the first one, which would show at once.
onMounted(() => props.current && setTimeout(() => row() && listbox.changeHighlight(row()!)));
watch(
  () => listbox.highlightedElement.value,
  (highlighted) => highlighted && highlighted === row() && emit('peek'),
  { flush: 'post', immediate: true },
);
onBeforeUnmount(() => emit('leave'));
</script>

<template>
  <span ref="marker" hidden />
</template>
