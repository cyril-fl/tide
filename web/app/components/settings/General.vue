<script setup lang="ts">
import type { Plan } from '~/types/items';

const { icons } = useIcons();
const { t, locale } = useI18n();
const api = useApi();
const patchMe = usePatchMe();
const { data: me } = useMe();
const { src: avatarSrc } = useAvatar();
const { plan, has } = usePlan();

// Each language in its own words. The layout watches me: it switches the interface once the API saved the choice.
const languages = [
  { label: 'Français', value: 'fr' },
  { label: 'English', value: 'en' },
];

async function changeLanguage(next: string) {
  await patchMe({ locale: next });
}

// The server's version, for an admin only.
const { data: version } = useLazyAsyncData(
  () => (me.value?.admin ? 'version' : 'version-hidden'),
  () => (me.value?.admin ? api<{ version: string }>('/api/version') : Promise.resolve(null)),
);

// The plans and their features come from the API, which alone decides what each plan has.
const { data: plans } = useLazyAsyncData('plans', () => api<Plan[]>('/api/plans'), { default: () => [] as Plan[] });
const planItems = computed(() =>
  plans.value.map(({ id }) => ({ label: t(`settings.plans.${id}`), value: id, disabled: !me.value })),
);
const planTiers = computed(() =>
  plans.value.map(({ id }) => ({
    id,
    title: t(`settings.plans.${id}`),
    highlight: !!me.value && plan.value === id,
    badge: me.value && plan.value === id ? t('settings.currentPlan') : undefined,
  })),
);
const planSections = computed(() =>
  listedFeatures(plans.value.flatMap((p) => p.features)).map(({ group, features }) => ({
    title: t(`settings.featureGroups.${group}`),
    features: features.map((feature) => ({
      title: t(`features.${feature}`),
      tiers: Object.fromEntries(plans.value.map((p) => [p.id, p.features.includes(feature)])),
    })),
  })),
);

// The settings switch between one page and a page per section: with the nav, the choice stays in view on its own page.
async function changePlan(next: string) {
  const saved = await patchMe({ plan: next });
  await navigateTo(saved.features.includes('settingsNav') ? '/settings/general' : '/settings', { replace: true });
}
</script>

<template>
  <section>
    <SettingsHeading id="general" />
    <ul class="divide-y divide-default rounded-lg border border-default">
      <!-- The Pro plan's settings nav has its own link to the account. -->
      <li v-if="!has('settingsNav')" class="flex flex-wrap items-center gap-4 px-4 py-3">
        <UAvatar :src="avatarSrc" :alt="me?.name" />
        <p class="min-w-0 flex-1 truncate text-sm">
          {{ $t('settings.loggedInAs') }} <span class="font-medium">{{ me?.name }}</span>
        </p>
        <UButton
          :label="$t('settings.manageAccount')"
          :ui="{ label: 'max-sm:sr-only' }"
          :icon="icons.account"
          to="/account"
          color="neutral"
          variant="outline"
        />
      </li>
      <li class="flex flex-wrap items-center gap-4 px-4 py-3">
        <div class="flex-1 basis-48">
          <p class="text-sm">{{ $t('settings.language') }}</p>
          <p class="text-xs text-muted">{{ $t('settings.languageDescription') }}</p>
        </div>
        <USelectMenu
          :model-value="locale"
          :items="languages"
          value-key="value"
          :search-input="false"
          :aria-label="$t('settings.language')"
          class="w-56"
          @update:model-value="changeLanguage"
        />
      </li>
      <li v-if="me?.admin && version" class="flex flex-wrap items-center gap-4 px-4 py-3">
        <p class="min-w-0 flex-1 text-sm text-muted">{{ $t('settings.version') }}</p>
        <span class="font-mono text-xs text-muted">{{ version.version }}</span>
      </li>
    </ul>
    <h3 class="mt-6 mb-2 text-xs font-medium text-muted">{{ $t('settings.pro') }}</h3>
    <div class="overflow-hidden rounded-lg border border-default">
      <div class="flex flex-wrap items-center gap-4 border-b border-default px-4 py-3">
        <p class="min-w-0 flex-1 text-sm">{{ $t('settings.plan') }}</p>
        <UTabs
          :model-value="plan"
          :items="planItems"
          :content="false"
          size="sm"
          :aria-label="$t('settings.plan')"
          class="w-56"
          @update:model-value="changePlan(String($event))"
        />
      </div>
      <!-- A table at every width (UPricingTable lists each plan apart on a phone); scrolls sideways only on a screen narrower than its plan names (iPhone SE). -->
      <UPricingTable
        :tiers="planTiers"
        :sections="planSections"
        :caption="$t('settings.plan')"
        :ui="{
          root: 'overflow-x-auto',
          table: 'table table-auto',
          th: 'px-3 py-2 sm:px-4',
          td: 'px-2 py-2',
          tier: 'w-24 px-1 py-2 text-center sm:px-2',
          tierTitleWrapper: 'justify-center',
          tierTitle: 'text-xs font-medium whitespace-nowrap sm:text-sm',
          tierBadge: 'sr-only',
          tierDescription: 'hidden',
          tierPriceWrapper: 'hidden',
          sectionTitle: 'text-xs font-medium text-muted',
          featureTitle: 'text-xs',
          list: 'hidden',
        }"
      >
        <template #tier-title="{ tier }">
          <span class="inline-flex items-center gap-1"
            ><UIcon v-if="tier.id !== 'base'" :name="icons.pro" />{{ tier.title }}</span
          >
        </template>
        <template #feature-value="{ feature, tier }">
          <UIcon
            v-if="feature.tiers?.[tier.id]"
            :name="icons.current"
            :aria-label="$t('settings.included')"
            class="size-4 text-primary"
          />
          <UIcon v-else :name="icons.divider" :aria-label="$t('settings.notIncluded')" class="size-4 text-dimmed" />
        </template>
      </UPricingTable>
    </div>
  </section>
</template>
