<script setup lang="ts">
const { icons } = useIcons();

// The zoom of the graph, a level between min and max (2 ** level × 100 %); mini && selected: a button to the full graph.
const props = defineProps<{ level: number; min: number; max: number; mini?: boolean; selected?: string }>();
const emit = defineEmits<{ zoom: [level: number]; recenter: [] }>();

// @pointerdown.stop: a click on a button is not the start of a drag; @click.stop: a tap between two buttons does not
// open the square under the bar. Bigger buttons for a finger.

// Every step of zoom, picked from the menu of the percentage.
const zoomLevels = computed(() =>
  Array.from({ length: props.max - props.min + 1 }, (_, i) => props.min + i).map((step) => ({
    label: `${2 ** step * 100} %`,
    type: 'checkbox' as const,
    checked: step === props.level,
    onSelect: () => emit('zoom', step),
  })),
);
</script>

<template>
  <!-- off-grid: a finger's button is 40 px, its 20 px icon and p-2.5. -->
  <div
    class="absolute right-4 bottom-4 z-30 flex gap-1 rounded-md bg-default/80 p-1 backdrop-blur pointer-coarse:gap-1 pointer-coarse:p-1 pointer-coarse:[&_button]:p-2.5"
    data-tools
    @pointerdown.stop
    @click.stop
  >
    <IconButton
      :icon="icons.zoomOut"
      :label="$t('graph.zoomOut')"
      size="sm"
      :disabled="level <= min"
      @click="emit('zoom', level - 1)"
    />
    <!-- Between − and +, wide enough for 3200 %: the bar keeps its width from one step to the next. -->
    <UDropdownMenu :items="zoomLevels" :content="{ side: 'top', align: 'center' }">
      <UButton
        :label="`${2 ** level * 100} %`"
        :aria-label="$t('graph.zoomLevel')"
        color="neutral"
        variant="ghost"
        size="sm"
        class="w-14 justify-center text-xs text-muted tabular-nums"
      />
    </UDropdownMenu>
    <IconButton
      :icon="icons.zoomIn"
      :label="$t('graph.zoomIn')"
      size="sm"
      :disabled="level >= max"
      @click="emit('zoom', level + 1)"
    />
    <IconButton :icon="icons.recenter" :label="$t('graph.recenter')" size="sm" @click="emit('recenter')" />
    <IconButton
      v-if="mini && selected"
      :icon="icons.expand"
      :label="$t('related.showGraph')"
      :to="{ path: '/graph', query: { note: selected } }"
      size="sm"
    />
  </div>
</template>
