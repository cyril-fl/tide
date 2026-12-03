<script setup lang="ts">
import { en, fr } from '@nuxt/ui/locale';

const { locale } = useI18n();
const { appName } = useAppConfig();
const uiLocale = computed(() => (locale.value === 'en' ? en : fr));
useHead({ titleTemplate: (title) => (title ? `${appName} - ${title}` : appName) });
</script>

<template>
  <UApp :locale="uiLocale" :toaster="{ position: 'bottom-right' }">
    <NuxtLayout>
      <NuxtPage />
    </NuxtLayout>
    <AppContextMenu />
  </UApp>
</template>
