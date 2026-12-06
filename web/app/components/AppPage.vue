<script setup lang="ts">
// Every page but the note's: a bar on top that stays (the sidebar's toggle on a small screen, the title, the actions),
// the body that scrolls under it, and the note's footer at the bottom (the path, then the page's own actions).
defineProps<{
  title: string;
  /** Muted after the title: a count, the text searched. */
  headline?: string;
  /** The folder path of PathNav, or crumbs of its own; neither: the page's place among the notes. */
  path?: string;
  crumbs?: { label: string; to?: string }[];
}>();

// The body scrolls, not the window: the router cannot keep its place, so the page puts it back when shown again.
const key = useRoute().fullPath;
const { icons } = useIcons();
const selection = useSelection();
const selecting = useSelecting();
function done() {
  selection.value = [];
  selecting.value = false;
}
const body = useTemplateRef('body');
onBeforeUnmount(() => body.value && positions.set(key, body.value.scrollTop));
onMounted(() => {
  const element = body.value;
  const top = positions.get(key);
  if (!element || !top) return;
  // The list may still be loading: try again each frame until it is tall enough, for 2 s at most or until a touch.
  const end = performance.now() + 2000;
  let stopped = false;
  const stop = () => (stopped = true);
  element.addEventListener('wheel', stop, { once: true, passive: true });
  element.addEventListener('touchstart', stop, { once: true, passive: true });
  const step = () => {
    if (stopped || !element.isConnected) return;
    element.scrollTop = top;
    if (Math.abs(element.scrollTop - top) > 1 && performance.now() < end) requestAnimationFrame(step);
  };
  step();
});
</script>

<script lang="ts">
// The scroll of each page left, by its full path, for the tab's life.
const positions = new Map<string, number>();
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col">
    <!-- The look of the former page header: no line under it, the big title in the page's margins. -->
    <UDashboardNavbar
      :title="title"
      :ui="{
        root: 'h-auto border-b-0 px-4 pt-4 sm:px-8 sm:pt-8',
        title: 'text-2xl tracking-tight',
        right: 'gap-0.5',
      }"
    >
      <template v-if="headline" #trailing>
        <span class="shrink-0 text-sm font-normal text-muted">{{ headline }}</span>
      </template>
      <template #right>
        <!-- The selection mode of a touch screen (useSelecting) puts its Done in place of the page's actions. -->
        <UButton
          v-if="selecting"
          :icon="icons.current"
          :aria-label="$t('folder.done')"
          color="primary"
          variant="soft"
          size="xs"
          @click="done"
        />
        <slot v-else name="actions" />
      </template>
    </UDashboardNavbar>
    <div ref="body" data-slot="body" class="flex min-h-0 flex-1 flex-col overflow-y-auto">
      <slot />
    </div>
    <footer class="shrink-0 border-t border-default px-4 sm:px-8">
      <div class="flex h-9 items-center gap-2 text-xs text-muted">
        <PathNav :path="path" :crumbs="crumbs" />
        <slot name="footer" />
      </div>
    </footer>
  </div>
</template>
