<script setup lang="ts">
// The root, where a drop moves an item out of its folder, over the tree.
const { icons } = useIcons();
const route = useRoute();
const { createFolder } = useItems();
const rootLink = useTemplateRef('rootLink');
const isOverRoot = useDropFolder(rootLink, () => null);
</script>

<template>
  <section>
    <div class="flex items-center">
      <NuxtLink
        ref="rootLink"
        to="/"
        class="row flex-1 font-medium"
        :class="{ 'row-active': route.path === '/', 'row-over': isOverRoot }"
      >
        <UIcon :name="icons.notes" class="size-4 shrink-0" />
        {{ $t('common.notes') }}
      </NuxtLink>
      <IconButton :icon="icons.add" :label="$t('common.newFolder')" size="xs" @click="createFolder()" />
    </div>
    <FolderTree />
  </section>
</template>
