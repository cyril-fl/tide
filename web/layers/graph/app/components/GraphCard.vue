<script setup lang="ts">
import type { NotesGraph } from '~/types/items';

type Note = NotesGraph['notes'][number];

// The card of the hovered square: its note, path, #tags and links, or the titles of its notes.
const props = defineProps<{ notes: Note[]; linksOf: Map<string, string[]>; byId: Map<string, Note> }>();

const CARD_TITLES = 5;
const cardLinks = computed(() => [...new Set(props.notes.flatMap((note) => props.linksOf.get(note.id) ?? []))]);
const cardTags = computed(() =>
  [...countTags(props.notes)]
    .sort((a, b) => b[1] - a[1])
    .slice(0, 4)
    .map(([tag]) => `#${tag}`)
    .join(' '),
);
</script>

<template>
  <template v-if="notes.length === 1">
    <span class="shrink-0 truncate font-medium">{{ displayTitle(notes[0]!.title, $t('untitled')) }}</span>
    <span class="shrink-0 truncate text-muted">{{ notes[0]!.path }}</span>
  </template>
  <span v-else class="shrink-0 truncate font-medium">{{ $t('graph.notes', notes.length) }}</span>
  <span v-if="cardTags" class="shrink-0 truncate text-primary">{{ cardTags }}</span>
  <ul class="mt-1 flex min-h-0 flex-col gap-0.5 overflow-hidden border-t border-default pt-1">
    <template v-if="notes.length === 1">
      <li v-for="id in cardLinks.slice(0, CARD_TITLES)" :key="id" class="flex gap-2">
        <span class="truncate">{{ displayTitle(byId.get(id)?.title, $t('untitled')) }}</span>
        <span class="ml-auto shrink-0 text-primary">{{ $t('graph.link') }}</span>
      </li>
      <li v-if="!cardLinks.length" class="text-muted">{{ $t('graph.noLink') }}</li>
    </template>
    <template v-else>
      <li v-for="note in notes.slice(0, CARD_TITLES)" :key="note.id" class="truncate">
        {{ displayTitle(note.title, $t('untitled')) }}
      </li>
      <li v-if="notes.length > CARD_TITLES" class="text-muted">
        {{ $t('graph.more', notes.length - CARD_TITLES) }}
      </li>
    </template>
  </ul>
  <span v-if="notes.length > 1" class="shrink-0 text-muted">{{ $t('graph.links', cardLinks.length) }}</span>
</template>
