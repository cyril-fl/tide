<script setup lang="ts">
import { createReusableTemplate } from '@vueuse/core';
import type { Pinned } from '~/types/items';

// A section of folders or notes: favorites, pinned, recent. With unpinLabel the icon is the button that unpins.
defineProps<{ title: string; items: Pinned[]; icon: string; unpinLabel?: string }>();

const { icons } = useIcons();
const route = useRoute();
const { pinItem } = useItems();
const { itemMenu } = useItemMenus();
const { besideClick } = useSplit();
const [DefineTitle, Title] = createReusableTemplate<{ item: Pinned }>();
const click = (item: Pinned, event: MouseEvent) => item.kind === 'note' && besideClick(item.id)(event);
</script>

<template>
  <DefineTitle v-slot="{ item }">
    <span class="truncate">{{ displayTitle(item.title, $t('untitled')) }}</span>
    <!-- At the end of the row, in line with the chevrons of the folders. -->
    <span v-if="item.readonly" class="ml-auto flex size-5 shrink-0 items-center justify-center">
      <UIcon :name="icons.lock" :aria-label="$t('note.readonly')" class="size-3.5 text-muted" />
    </span>
  </DefineTitle>

  <SidebarBlock v-if="items.length" :title="title">
    <UContextMenu v-for="item in items" :key="item.id" :items="itemMenu(item)">
      <div v-if="unpinLabel" class="row" :class="{ 'row-active': route.params.id === item.id }">
        <IconButton
          :icon="icon"
          :label="unpinLabel"
          color="primary"
          variant="link"
          size="sm"
          class="shrink-0 p-0"
          @click="pinItem(item, false)"
        />
        <NuxtLink
          :to="`/${item.kind}s/${item.id}`"
          class="flex min-w-0 flex-1 items-center gap-2 self-stretch leading-7"
          @click="click(item, $event)"
        >
          <Title :item="item" />
        </NuxtLink>
      </div>
      <NuxtLink
        v-else
        :to="`/${item.kind}s/${item.id}`"
        class="row"
        :class="{ 'row-active': route.params.id === item.id }"
        @click="click(item, $event)"
      >
        <UIcon :name="icon" class="size-4 shrink-0 text-muted" />
        <Title :item="item" />
      </NuxtLink>
    </UContextMenu>
  </SidebarBlock>
</template>
