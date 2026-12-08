<script setup lang="ts">
/** The folder path, '/A/B', as a breadcrumb, with the history's back and forward buttons. A page outside the folders passes its own crumbs. */
const props = defineProps<{ path?: string; crumbs?: { label: string; to?: string }[] }>();

const { icons } = useIcons();
const { t } = useI18n();

// Read only for a folder path: a call that answers clears the slow network's badge, a page of crumbs needs none.
const destinations = props.crumbs ? undefined : useDestinations();

// TODO: matches folders by path, a folder name holding '/' gets no link; ask the API for the ancestors' ids if that matters.
const breadcrumb = computed(() => {
  if (props.crumbs || !destinations) return props.crumbs ?? [];
  const byPath = new Map(destinations.value.map((folder) => [folder.label, folder.value]));
  const names = (props.path ?? '').split('/').filter(Boolean);
  return [
    { label: t('common.notes'), to: '/' },
    ...names.map((name, index) => {
      const folderId = byPath.get(`/${names.slice(0, index + 1).join('/')}`);
      return { label: name, to: folderId && `/folders/${folderId}` };
    }),
  ];
});

const router = useRouter();
const route = useRoute();
// vue-router keeps the neighbours of the current entry in history.state; route.fullPath makes it re-read on each navigation.
const canGoBack = computed(() => route.fullPath && !!window.history.state?.back);
const canGoForward = computed(() => route.fullPath && !!window.history.state?.forward);
</script>

<template>
  <!-- Plain muted text like the other pages' subtitles: no crumb is styled active, the path reads as before, its parts just link. -->
  <div class="flex min-w-0 items-center gap-1 text-xs text-muted">
    <UButton
      :icon="icons.back"
      color="neutral"
      variant="link"
      size="xs"
      class="shrink-0 p-0 text-muted max-sm:hidden"
      :aria-label="$t('path.back')"
      :disabled="!canGoBack"
      @click="router.back()"
    />
    <UButton
      :icon="icons.forward"
      color="neutral"
      variant="link"
      size="xs"
      class="mr-1 shrink-0 p-0 text-muted max-sm:hidden"
      :aria-label="$t('path.forward')"
      :disabled="!canGoForward"
      @click="router.forward()"
    />
    <!-- On a phone the path is a menu on its last folder, the full crumbs do not fit beside the footer's buttons; back and
         forward close its list, nearest the thumb, side by side. -->
    <UDropdownMenu
      v-if="breadcrumb.length"
      :items="[
        breadcrumb.map((crumb, index) =>
          // The current folder stands out, with the button's icon; its parents are dimmer.
          index === breadcrumb.length - 1
            ? { label: crumb.label, to: crumb.to, disabled: !crumb.to, icon: icons.folderOpen }
            : { label: crumb.label, to: crumb.to, disabled: !crumb.to, icon: icons.folder, class: 'text-muted' },
        ),
        [{ slot: 'history' as const }],
      ]"
      :content="{ side: 'top', align: 'start' }"
      :ui="{ content: 'max-w-72' }"
    >
      <template #history>
        <div class="flex w-full justify-around">
          <UButton
            :icon="icons.back"
            color="neutral"
            variant="ghost"
            :aria-label="$t('path.back')"
            :disabled="!canGoBack"
            @click="router.back()"
          />
          <UButton
            :icon="icons.forward"
            color="neutral"
            variant="ghost"
            :aria-label="$t('path.forward')"
            :disabled="!canGoForward"
            @click="router.forward()"
          />
        </div>
      </template>
      <UButton
        :label="breadcrumb.at(-1)!.label"
        :icon="icons.folderOpen"
        :aria-label="$t('path.breadcrumb')"
        color="neutral"
        variant="link"
        size="xs"
        class="min-w-0 p-0 font-normal text-muted sm:hidden"
      />
    </UDropdownMenu>
    <UBreadcrumb
      class="hidden min-w-0 sm:flex"
      :items="breadcrumb.map((crumb) => ({ ...crumb, active: false }))"
      :aria-label="$t('path.breadcrumb')"
      :ui="{
        list: 'min-w-0 gap-1',
        item: 'min-w-0',
        link: 'min-w-0 text-xs font-normal',
        linkLabel: 'truncate',
        separator: 'text-muted',
      }"
    >
      <template #separator><span>/</span></template>
    </UBreadcrumb>
  </div>
</template>
