<script setup lang="ts">
import type { Item, User } from '~/types/items';

const { icons } = useIcons();

// checkable: the selection mode's checkbox in the top left corner, where a finger starts the lasso (useLasso).
// text: what the card shows of a note (a search's snippet); the start of the note when none, or only the title line.
const props = defineProps<{
  item: Item;
  selected?: boolean;
  previewed?: boolean;
  text?: string;
  checkable?: boolean;
}>();

const { has } = usePlan();
const me = useNuxtData<User>('me').data;
// An Ultra feature the account may turn off: without it, every card shows its icon, a search's included.
const previews = computed(() => has('notePreviews') && !!me.value?.note_previews);

const link = useTemplateRef('link');
const { isFolder, pinned, to, isOver, date } = useItemLink(link, () => props.item);
// Room on the right for the pin and lock icons.
const badges = computed(() =>
  pinned.value && props.item.readonly ? 'pr-10' : pinned.value || props.item.readonly ? 'pr-5' : '',
);
const given = computed(() => (previews.value ? withoutTitle(props.text ?? '') : ''));
const preview = useNotePreview(() =>
  previews.value && !isFolder.value && !given.value
    ? { id: props.item.id, version: props.item.updated_at ?? props.item.created_at }
    : undefined,
);
const shown = computed(() => given.value || preview.value);
const { t } = useI18n();
const labels = computed(() =>
  Object.fromEntries(['note', 'tip', 'warning', 'danger'].map((type) => [type, t(`note.callouts.${type}`)])),
);
// A search's snippet is a fragment, kept as text; the start of the note is drawn like the note.
const apiBase = useRuntimeConfig().public.apiBase;
const html = computedAsync(
  () => (!given.value && preview.value ? tileHTML(preview.value, labels.value, apiBase) : ''),
  '',
);
</script>

<template>
  <NuxtLink ref="link" :to="to" class="group flex min-w-0 flex-col gap-2">
    <div
      class="tile relative"
      :class="{
        'items-start justify-start': shown,
        'tile-over': isOver,
        'tile-selected': selected && !isOver,
        'tile-previewed': previewed && !selected && !isOver,
      }"
    >
      <!-- An image that fails to load (a PDF cited as one, #261) leaves the tile: error does not bubble, captured here. -->
      <!-- eslint-disable vue/no-v-html -- built by ProseMirror from the note, its text escaped (tilePreview) -->
      <div
        v-if="html"
        class="tile-text"
        :class="badges"
        @error.capture="($event.target as HTMLElement).remove()"
        v-html="html"
      />
      <!-- eslint-enable vue/no-v-html -->
      <p v-else-if="shown" class="line-clamp-6 text-muted" :class="badges">
        {{ shown }}
      </p>
      <UIcon
        v-else
        :name="isFolder ? icons.folder : icons.note"
        class="size-10"
        :class="selected ? 'text-primary' : 'text-dimmed'"
      />
      <span v-if="checkable" data-check class="absolute top-0 left-0 flex p-2">
        <UCheckbox
          :model-value="selected"
          :ui="{ base: 'bg-default/60 backdrop-blur-sm' }"
          tabindex="-1"
          aria-hidden="true"
          class="pointer-events-none"
        />
      </span>
      <div v-if="pinned || item.readonly" class="absolute top-2 right-2 flex gap-1 text-muted">
        <UIcon v-if="pinned" :name="icons.pin" :aria-label="$t('note.pinned')" class="size-4" />
        <UIcon v-if="item.readonly" :name="icons.lock" :aria-label="$t('note.readonly')" class="size-4" />
      </div>
    </div>
    <div class="min-w-0 text-center text-xs">
      <p class="truncate" :class="{ 'text-primary': selected }">{{ displayTitle(item.title, $t('untitled')) }}</p>
      <p v-if="item.created_at" class="text-muted">{{ date }}</p>
    </div>
  </NuxtLink>
</template>
