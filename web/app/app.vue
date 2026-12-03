<script setup lang="ts">
import { en, fr } from '@nuxt/ui/locale';

const { locale } = useI18n();
const { appName } = useAppConfig();
const uiLocale = computed(() => (locale.value === 'en' ? en : fr));
useHead({ titleTemplate: (title) => (title ? `${appName} - ${title}` : appName) });
// Safari on iOS applies :active on a tap only while a touchstart listener exists: the menus light the item pressed.
useEventListener(document, 'touchstart', () => {}, { passive: true });
</script>

<template>
  <UApp :locale="uiLocale" :toaster="{ position: 'bottom-right' }">
    <NuxtLayout>
      <NuxtPage />
    </NuxtLayout>
  </UApp>
</template>
