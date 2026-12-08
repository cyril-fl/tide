<script setup lang="ts" generic="S extends string">
// The placeholder and aria-label go to the menu, not to the chips' wrapper.
defineOptions({ inheritAttrs: false });

const props = defineProps<{
  options: { label: string; value: string }[];
  looks: Record<S, { icon: string; color: 'primary' | 'neutral' | 'error' }>;
  next: Record<S, S>;
  initial: S;
  kind: 'tag' | 'folder';
}>();
const chips = defineModel<{ id: string; state: S }[]>({ required: true });

const { icons } = useIcons();
const name = (id: string) => props.options.find((o) => o.value === id)?.label ?? '';
const pickable = computed(() => props.options.filter((o) => !chips.value.some((c) => c.id === o.value)));
function add(ids: string[]) {
  for (const id of ids) if (!chips.value.some((c) => c.id === id)) chips.value.push({ id, state: props.initial });
}
</script>

<template>
  <div class="flex flex-col gap-2">
    <div v-if="chips.length" class="flex flex-wrap gap-1.5">
      <UFieldGroup v-for="chip in chips" :key="chip.id" class="max-w-full">
        <UButton
          :icon="looks[chip.state].icon"
          :label="name(chip.id)"
          :color="looks[chip.state].color"
          variant="soft"
          size="xs"
          class="min-w-0"
          :ui="{ label: 'truncate' }"
          :aria-label="$t(`search.saved.${kind}State.${chip.state}`, { [kind]: name(chip.id) })"
          @click="chip.state = next[chip.state]"
        />
        <UButton
          :icon="icons.close"
          :color="looks[chip.state].color"
          variant="soft"
          size="xs"
          :aria-label="$t(`search.saved.${kind}Remove`, { [kind]: name(chip.id) })"
          @click="chips = chips.filter((c) => c.id !== chip.id)"
        />
      </UFieldGroup>
    </div>
    <UInputMenu
      v-bind="$attrs"
      :model-value="[]"
      multiple
      open-on-click
      :items="pickable"
      value-key="value"
      class="w-full"
      @update:model-value="add"
    />
  </div>
</template>
