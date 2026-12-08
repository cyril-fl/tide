<script setup lang="ts">
// The account's avatar, which opens its menu: beside the rail, under the panel's.
defineProps<{ rail?: boolean }>();
const { accountMenu } = useSidebarNav();
const { data: me } = useNuxtData<{ name: string }>('me');
const { src } = useAvatar();
const { t } = useI18n();
</script>

<template>
  <UDropdownMenu :items="accountMenu" :content="{ side: rail ? 'right' : 'bottom', align: 'start' }">
    <UButton color="neutral" variant="ghost" :size="rail ? undefined : 'sm'" :aria-label="t('sidebar.accountMenu')">
      <UAvatar :src="src" :alt="me?.name" :size="rail ? 'xs' : '2xs'" />
    </UButton>
  </UDropdownMenu>
</template>
