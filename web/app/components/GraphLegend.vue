<script setup lang="ts">
// The shades, as GitHub's contributions: a fixed width while the zoom changes what each stands for, in its tooltip.
const props = defineProps<{ shades: number[]; steps: number[] }>();
const legend = computed(() => shadeLegend(props.shades, props.steps));
</script>

<template>
  <div
    class="absolute bottom-3 left-3 z-30 flex items-center gap-1 rounded-md bg-default/80 px-2 py-1.5 text-xs text-muted backdrop-blur"
    data-tools
    @pointerdown.stop
    @click.stop
  >
    {{ $t('graph.fewer') }}
    <UTooltip
      v-for="{ amount, range } in legend"
      :key="amount"
      :text="range ? $t('graph.perCell', { range: range.text }, range.high) : $t('graph.unusedShade')"
    >
      <span
        class="size-2.5 rounded-[3px]"
        :style="{ background: `color-mix(in srgb, var(--ui-primary) ${amount * 100}%, var(--ui-bg))` }"
      />
    </UTooltip>
    {{ $t('graph.denser') }}
  </div>
</template>
