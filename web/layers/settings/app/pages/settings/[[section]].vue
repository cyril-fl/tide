<script setup lang="ts">
// Decided before the page renders, so the Pro mode never shows every section first and then jumps to one.
definePageMeta({
  middleware: async (to) => {
    // Kept as the layout's me, so the sidebar draws the settings nav from the start too.
    const me = await loadMe();
    // A page per section is the Pro mode's: without it, /settings shows them all; with it, /settings opens the first.
    const section = to.params.section as string | undefined;
    if (me?.features.includes('settingsNav')) {
      if (!settingsSections.some(({ id }) => id === section)) return navigateTo('/settings/general', { replace: true });
    } else if (section) return navigateTo('/settings', { replace: true });
  },
});

// /settings shows every section; /settings/<section> one, the page of the Pro mode's settings nav.
// A section is mounted only where it shows: it reads its data (every note's links, the files, the accounts) only then.
const route = useRoute();
const current = computed(() => route.params.section as SettingsSection | undefined);
const show = (id: SettingsSection) => !current.value || current.value === id;

const { data: me } = useMe();
</script>

<template>
  <AppPage
    :title="current ? $t(`settings.sections.${current}`) : $t('common.settings')"
    :crumbs="[
      { label: $t('common.notes'), to: '/' },
      { label: $t('common.settings'), to: '/settings' },
    ]"
  >
    <div class="space-y-10 p-4 sm:p-8">
      <SettingsGeneral v-if="show('general')" />
      <SettingsAppearance v-if="show('appearance')" />
      <SettingsContent v-if="show('content')" />
      <section v-if="show('applications')">
        <SettingsHeading id="applications" />
        <SettingsApiTokens />
      </section>
      <SettingsData v-if="show('data')" />
      <SettingsAccounts v-if="show('accounts') && me?.admin" />
    </div>
  </AppPage>
</template>
