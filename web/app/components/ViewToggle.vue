<script setup lang="ts">
const { icons } = useIcons();

const view = useView();
const { on, available, active } = usePreview();
</script>

<template>
  <IconButton
    :icon="view === 'grid' ? icons.list : icons.grid"
    :label="view === 'grid' ? $t('folder.listView') : $t('folder.gridView')"
    @click="view = view === 'grid' ? 'list' : 'grid'"
  />
  <!-- The lists in rows beside the note clicked, read only (#256). -->
  <IconButton
    v-if="available"
    :icon="icons.beside"
    :label="$t('folder.preview')"
    :color="active ? 'primary' : 'neutral'"
    :aria-pressed="active"
    @click="on = !on"
  />
</template>
