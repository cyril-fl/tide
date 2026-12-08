<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router';

// One entry of the sidebar, in its two forms: an icon with its tooltip in the rail, a row with its label in the panel.
// active: lit or not; left out (undefined, not the false Vue gives an absent boolean), when the page is its own, in the
// rail as Nuxt UI matches the route.
const props = withDefaults(
  defineProps<{ icon: string; label: string; to?: RouteLocationRaw; rail?: boolean; active?: boolean }>(),
  { to: undefined, active: undefined },
);
const emit = defineEmits<{ click: [] }>();
const route = useRoute();
const lit = computed(() => props.active ?? route.path === props.to);
</script>

<template>
  <IconButton
    v-if="rail"
    :icon="icon"
    :label="label"
    :to="to"
    side="right"
    :active="active"
    :active-variant="active === false ? undefined : 'soft'"
    @click="emit('click')"
  />
  <NuxtLink v-else-if="to" :to="to" class="row" :class="{ 'row-active': lit }">
    <UIcon :name="icon" class="size-4 shrink-0" />
    {{ label }}
  </NuxtLink>
  <button v-else type="button" class="row" @click="emit('click')">
    <UIcon :name="icon" class="size-4 shrink-0" />
    {{ label }}
  </button>
</template>
