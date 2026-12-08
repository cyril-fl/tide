<script setup lang="ts" generic="S extends string">
// The placeholder and aria-label go to the menu, not to the chips' wrapper.
defineOptions({ inheritAttrs: false });

const props = defineProps<{
  options: { label: string; value: string; description?: string; path?: string }[];
  looks: Record<S, { icon?: string; color: 'primary' | 'neutral' | 'error' }>;
  next: Record<S, S>;
  initial: S;
  kind: 'tag' | 'folder';
  // The labels' prefix: <keys>State.<state> and <keys>Remove, given the chip's name as {tag} or {folder}.
  keys: string;
}>();
// create: a name typed that is no option, when the menu offers to create it (create-item).
const emit = defineEmits<{ create: [name: string] }>();
const chips = defineModel<{ id: string; state: S }[]>({ required: true });

const { icons } = useIcons();
const option = (id: string) => props.options.find((o) => o.value === id);
// For the screen readers: a folder's path, a tag's #name.
const fullName = (id: string) => option(id)?.path ?? option(id)?.label ?? '';
// For the tooltip: a folder as the menu shows it, its parent's path then its name.
function tooltip(id: string) {
  const { label = '', description } = option(id) ?? {};
  return description ? `${description} / ${label}` : label;
}
// A chip shows the name alone; two chips of the same name show their parent too (Cuisine / Italie), a phone has no tooltip.
function name(id: string) {
  const { label = '', description } = option(id) ?? {};
  const twin = chips.value.some((c) => c.id !== id && option(c.id)?.label === label);
  return twin && description ? `${description.split(' / ').at(-1)} / ${label}` : label;
}
const pickable = computed(() => props.options.filter((o) => !chips.value.some((c) => c.id === o.value)));
// One array for good: a new [] at each render would clear what is typed in the menu when a chip changes.
const none: string[] = [];
// Cleared once a chip is created, as the menu does once one is picked.
const term = ref('');
function create(name: string) {
  term.value = '';
  emit('create', name);
}
function add(ids: string[]) {
  for (const id of ids) if (!chips.value.some((c) => c.id === id)) chips.value.push({ id, state: props.initial });
}
</script>

<template>
  <div class="flex flex-col gap-2">
    <div v-if="chips.length" class="flex flex-wrap gap-1">
      <UFieldGroup v-for="chip in chips" :key="chip.id" class="max-w-full">
        <UTooltip :text="tooltip(chip.id)" :disabled="tooltip(chip.id) === name(chip.id)">
          <UButton
            :icon="looks[chip.state].icon"
            :label="name(chip.id)"
            :color="looks[chip.state].color"
            variant="soft"
            size="xs"
            class="min-w-0"
            :ui="{ label: 'truncate' }"
            :aria-label="$t(`${keys}State.${chip.state}`, { [kind]: fullName(chip.id) })"
            @click="chip.state = next[chip.state]"
          />
        </UTooltip>
        <UButton
          :icon="icons.close"
          :color="looks[chip.state].color"
          variant="soft"
          size="xs"
          :aria-label="$t(`${keys}Remove`, { [kind]: fullName(chip.id) })"
          @click="chips = chips.filter((c) => c.id !== chip.id)"
        />
      </UFieldGroup>
    </div>
    <UInputMenu
      v-bind="$attrs"
      v-model:search-term="term"
      :filter-fields="['label', 'description']"
      :model-value="none"
      multiple
      open-on-click
      :items="pickable"
      value-key="value"
      class="w-full"
      @update:model-value="add"
      @create="create"
    />
  </div>
</template>
