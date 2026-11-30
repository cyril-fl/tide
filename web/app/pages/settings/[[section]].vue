<script setup lang="ts">
import type { TableColumn } from '@nuxt/ui';
import type { Account, BrokenLink, Invite, NoteFile, NoteStats, Plan, User } from '~/types/items';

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

const { icons } = useIcons();
const { t, locale } = useI18n();

// /settings shows every section; /settings/<section> one, the page of the Pro mode's settings nav.
const route = useRoute();
const current = computed(() => route.params.section as SettingsSection | undefined);
const show = (id: SettingsSection) => !current.value || current.value === id;

const api = useApi();
const toast = useToast();
// The API sends the zip as an attachment: a plain link downloads it.
const exportURL = `${useRuntimeConfig().public.apiBase}/api/export`;

const { data: me } = useMe();
const avatarSrc = computed(
  () => me.value?.avatar && imageSrc(`/api/files/${me.value.avatar}`, useRuntimeConfig().public.apiBase),
);

// Each language in its own words. The layout watches me: it switches the interface once the API saved the choice.
const languages = [
  { label: 'Français', value: 'fr' },
  { label: 'English', value: 'en' },
];

async function changeLanguage(next: string) {
  me.value = await api<User>('/api/me', { method: 'PATCH', body: { locale: next } });
}

// The layout applies the theme of me, and saves the mode to the account whenever it changes.
const colorMode = useColorMode();
const { sections: sidebar } = useSidebarSections();
const modes = computed(() => [
  { label: t('settings.modeSystem'), value: 'system', icon: icons.systemMode },
  { label: t('settings.modeLight'), value: 'light', icon: icons.lightMode },
  { label: t('settings.modeDark'), value: 'dark', icon: icons.darkMode },
]);

async function changeTheme(next: string) {
  me.value = await api<User>('/api/me', { method: 'PATCH', body: { theme: next } });
}

const { plan, has } = usePro();

const sidebarSections = computed(() => sidebar.value.filter((s) => s.id !== 'savedSearches' || has('savedSearches')));
// Read only where the section shows: it opens every note of the account.
const showLinks = computed(() => show('content') && has('brokenLinks'));
// A key per state: another section's page, still mounted during the navigation, would hand over its null.
const { data: brokenLinks } = useLazyAsyncData(
  () => (showLinks.value ? 'broken-links' : 'broken-links-hidden'),
  () => (showLinks.value ? api<BrokenLink[]>('/api/links/broken') : Promise.resolve(null)),
);
// Read only where the section shows, like the links.
const showStorage = computed(() => show('data'));
const { data: files } = useLazyAsyncData(
  () => (showStorage.value ? 'files' : 'files-hidden'),
  () => (showStorage.value ? api<NoteFile[]>('/api/files') : Promise.resolve(null)),
);
const { data: stats } = useLazyAsyncData(
  () => (showStorage.value ? 'note-stats' : 'note-stats-hidden'),
  () => (showStorage.value ? api<NoteStats>('/api/me/stats') : Promise.resolve(null)),
);
const used = computed(() => (files.value ?? []).reduce((sum, file) => sum + file.size, 0));
// The bar splits the notes' bytes in the base and the files' in Silo.
const total = computed(() => (stats.value?.size ?? 0) + used.value);
// The kinds the account has, each with its share of the bar, as Apple's storage splits it.
const kinds = computed(() =>
  fileKinds
    .map((kind) => ({
      kind,
      files: (files.value ?? []).filter((file) => fileKind(file.content_type) === kind),
    }))
    .map(({ kind, files }) => ({ kind, count: files.length, size: files.reduce((sum, file) => sum + file.size, 0) }))
    .filter(({ size }) => size),
);
const kindStyles = {
  images: { color: 'bg-primary', icon: icons.image },
  documents: { color: 'bg-info', icon: icons.fileDocument },
  audio: { color: 'bg-warning', icon: icons.fileAudio },
  video: { color: 'bg-success', icon: icons.fileVideo },
} as const;
// The list, the Pro mode's, a page at a time: an account of photos keeps hundreds.
const filesPerPage = 20;
const filesPage = ref(1);
// The image shown under its row, like a snippet's text.
const openFile = ref<string>();
const apiBase = useRuntimeConfig().public.apiBase;
// The labels under the bar are tabs, the Pro mode's: the notes show nothing, a kind its files.
const storageTab = ref<'notes' | FileKind>('notes');
watch(storageTab, () => (filesPage.value = 1));
const storageTabs = computed(() => [
  {
    id: 'notes' as const,
    label: t('common.notes'),
    color: 'bg-inverted',
    count: stats.value?.notes ?? 0,
    size: stats.value?.size ?? 0,
  },
  ...kinds.value.map(({ kind, count, size }) => ({
    id: kind,
    label: t(`settings.fileKinds.${kind}`),
    color: kindStyles[kind].color,
    count,
    size,
  })),
]);
const tabFiles = computed(() =>
  has('storageFiles') && storageTab.value !== 'notes'
    ? (files.value ?? []).filter((file) => fileKind(file.content_type) === storageTab.value)
    : [],
);
const pagedFiles = computed(() =>
  tabFiles.value.slice((filesPage.value - 1) * filesPerPage, filesPage.value * filesPerPage),
);

const linkColors = { unresolved: 'warning', ambiguous: 'info', missing: 'error', file: 'error' } as const;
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
  me.value = await api<User>('/api/me', { method: 'PATCH', body: { plan: next } });
  await navigateTo(me.value.features.includes('settingsNav') ? '/settings/general' : '/settings', { replace: true });
}

// 0 never purges; a retention set by hand elsewhere stays in the list.
const retentions = computed(() =>
  [...new Set([0, 7, 30, 90, 365, me.value?.trash_retention_days ?? 30])]
    .sort((a, b) => a - b)
    .map((n) => ({ label: n ? t('settings.retentionDays', n) : t('settings.retentionNever'), value: n })),
);

async function changeRetention(next: number) {
  me.value = await api<User>('/api/me', { method: 'PATCH', body: { trash_retention_days: next } });
}

// As domain.NeighborsLimits: 0 shows them all.
const neighborsLimits = computed(() =>
  [20, 50, 100, 0].map((n) => ({ label: n ? String(n) : t('settings.neighborsAll'), value: n })),
);

async function changeNeighborsLimit(next: number) {
  me.value = await api<User>('/api/me', { method: 'PATCH', body: { neighbors_limit: next } });
}

// As domain.AfterMerges.
const afterMerges = computed(() =>
  ['ask', 'delete', 'keep'].map((value) => ({
    label: t(`settings.afterMerge${value[0]!.toUpperCase()}${value.slice(1)}`),
    value,
  })),
);

async function changeNotePreviews(next: boolean) {
  me.value = await api<User>('/api/me', { method: 'PATCH', body: { note_previews: next } });
}

// The lines of the graph's hovered square: at all, and which ones.
async function changeGraph(
  body: Partial<Pick<User, 'graph_links' | 'graph_note_links' | 'graph_tag_links' | 'graph_tags'>>,
) {
  me.value = await api<User>('/api/me', { method: 'PATCH', body });
}

async function changeAfterMerge(next: string) {
  me.value = await api<User>('/api/me', { method: 'PATCH', body: { after_merge: next } });
}

const { confirm, importNotes } = useDialogs();
const { addSavedSearch, addSavedGroup } = useSavedSearches();

// The accounts of the server, for an admin only: read where the section shows, like the links and the files.
const showAccounts = computed(() => show('accounts') && !!me.value?.admin);
const { data: version } = useLazyAsyncData(
  () => (me.value?.admin ? 'version' : 'version-hidden'),
  () => (me.value?.admin ? api<{ version: string }>('/api/version') : Promise.resolve(null)),
);
const { data: accounts, refresh: refreshAccounts } = useLazyAsyncData(
  () => (showAccounts.value ? 'accounts' : 'accounts-hidden'),
  () => (showAccounts.value ? api<Account[]>('/api/users') : Promise.resolve(null)),
);
const { data: invites, refresh: refreshInvites } = useLazyAsyncData(
  () => (showAccounts.value ? 'invites' : 'invites-hidden'),
  () => (showAccounts.value ? api<Invite[]>('/api/invites') : Promise.resolve(null)),
);

const accountSearch = ref('');
const accountsPerPage = 10;
const accountsPage = ref(1);
const foundAccounts = computed(() =>
  (accounts.value ?? []).filter((account) => account.name.toLowerCase().includes(accountSearch.value.toLowerCase())),
);
const pagedAccounts = computed(() =>
  foundAccounts.value.slice((accountsPage.value - 1) * accountsPerPage, accountsPage.value * accountsPerPage),
);
// A search that empties the page would show nothing at all.
watch(accountSearch, () => (accountsPage.value = 1));
const accountColumns = computed<TableColumn<Account>[]>(() => [
  { accessorKey: 'name', header: t('login.name') },
  { accessorKey: 'created_at', header: t('settings.accountCreated') },
  { id: 'actions' },
]);

// The base keeps the token sealed, so every pending invitation shows its own link. Its address is the page's own,
// the API not knowing where the app is served.
function inviteLink(token: string) {
  return `${window.location.origin}/signup?invite=${token}`;
}
const inviting = ref(false);
const invitesOpen = ref(false);

async function invite() {
  if (inviting.value) return; // a second click before the button renders disabled would make a second invitation
  inviting.value = true;
  try {
    const made = await api<{ invite: Invite }>('/api/invites', { method: 'POST' });
    await refreshInvites();
    invitesOpen.value = true; // the new link shows right away, the list being folded by default
    // The token is read from the list, where it comes back opened, and not from the answer of the creation.
    const token = (invites.value ?? []).find((pending) => pending.id === made.invite.id)?.token;
    if (token) await copyInvite(token);
  } finally {
    inviting.value = false;
  }
}

async function copyInvite(token: string) {
  // Over plain HTTP, or without the permission, the clipboard refuses: the link stays readable in the page.
  const copied = await navigator.clipboard.writeText(inviteLink(token)).then(
    () => true,
    () => false,
  );
  if (copied) toast.add({ title: t('settings.inviteCopied'), color: 'success' });
}

async function revokeInvite(id: string) {
  const confirmed = await confirm({ title: t('settings.revokeInvite'), action: t('settings.revoke') });
  if (!confirmed) return;
  await api(`/api/invites/${id}`, { method: 'DELETE' });
  await refreshInvites();
}

// The new password of the last account reset: the base keeps only its hash, so it shows until the page is left.
const reset = ref<{ name: string; password: string } | null>(null);

async function resetPassword(account: Account) {
  const confirmed = await confirm({
    title: t('settings.resetPassword', { name: account.name }),
    description: t('settings.resetPasswordConfirm'),
    action: t('settings.reset'),
  });
  if (!confirmed) return;
  const { password } = await api<{ password: string }>(`/api/users/${account.id}/password`, { method: 'POST' });
  reset.value = { name: account.name, password };
  await copyPassword(password);
}

async function copyPassword(password: string) {
  // Same as copyInvite: without the clipboard, the password stays readable in the page.
  const copied = await navigator.clipboard.writeText(password).then(
    () => true,
    () => false,
  );
  if (copied) toast.add({ title: t('settings.passwordCopied'), color: 'success' });
}

async function deleteAccount(account: Account) {
  const confirmed = await confirm({
    title: t('settings.deleteAccount', { name: account.name }),
    description: t('settings.deleteAccountConfirm'),
    action: t('common.delete'),
    expected: account.name,
  });
  if (!confirmed) return;
  await api(`/api/users/${account.id}`, { method: 'DELETE' });
  toast.add({ title: t('settings.accountDeleted', { name: account.name }), color: 'success' });
  await refreshAccounts();
}

async function deleteData() {
  const confirmed = await confirm({
    title: t('settings.deleteData'),
    description: t('settings.deleteDataConfirm'),
    action: t('settings.deleteData'),
    expected: me.value?.name,
  });
  if (!confirmed) return;
  await api('/api/me/data', { method: 'DELETE', timeout: API_SLOW });
  toast.add({ title: t('settings.dataDeleted'), color: 'success' });
  await useNuxtApp().callHook('note:changed');
}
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
      <section v-if="show('general')">
        <SettingsHeading id="general" />
        <ul class="divide-y divide-default rounded-lg border border-default">
          <!-- The Pro plan's settings nav has its own link to the account. -->
          <li v-if="!has('settingsNav')" class="flex flex-wrap items-center gap-4 px-4 py-3">
            <UAvatar :src="avatarSrc || undefined" :alt="me?.name" />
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

      <section v-if="show('appearance')">
        <SettingsHeading id="appearance" />
        <ul class="divide-y divide-default rounded-lg border border-default">
          <li class="px-4 py-3">
            <p class="text-sm">{{ $t('settings.theme') }}</p>
            <p class="mb-3 text-xs text-muted">{{ $t('settings.themeDescription') }}</p>
            <div class="grid grid-cols-[repeat(auto-fill,minmax(10rem,1fr))] gap-3">
              <ThemePreview
                v-for="theme in themes"
                :key="theme.id"
                :theme="theme"
                :active="me?.theme === theme.id"
                @click="changeTheme(theme.id)"
              />
            </div>
          </li>
          <li class="px-4 py-3">
            <p class="text-sm">{{ $t('settings.sidebar.title') }}</p>
            <p class="text-xs text-muted">{{ $t('settings.sidebar.description') }}</p>
            <ul class="mt-3 divide-y divide-default border-default pl-4">
              <SidebarSectionRow v-for="section in sidebarSections" :key="section.id" :section="section" />
            </ul>
          </li>
          <li class="flex flex-wrap items-center gap-4 px-4 py-3">
            <div class="flex-1 basis-48">
              <p class="text-sm">{{ $t('settings.mode') }}</p>
              <p class="text-xs text-muted">{{ $t('settings.modeDescription') }}</p>
            </div>
            <UTabs
              v-model="colorMode.preference"
              :items="modes"
              :content="false"
              size="sm"
              :ui="{ label: 'max-sm:sr-only' }"
              :aria-label="$t('settings.mode')"
            />
          </li>
          <li class="flex flex-wrap items-center gap-4 px-4 py-3">
            <div class="flex-1 basis-48">
              <p class="text-sm">{{ $t('settings.neighbors') }}</p>
              <p class="text-xs text-muted">{{ $t('settings.neighborsDescription') }}</p>
            </div>
            <USelectMenu
              :model-value="me?.neighbors_limit"
              :items="neighborsLimits"
              value-key="value"
              :search-input="false"
              :aria-label="$t('settings.neighbors')"
              class="w-56"
              @update:model-value="changeNeighborsLimit"
            />
          </li>
          <li v-if="has('notePreviews')" class="flex flex-wrap items-center gap-4 px-4 py-3">
            <div class="flex-1 basis-48">
              <p class="text-sm">{{ $t('settings.notePreviews') }}</p>
              <p class="text-xs text-muted">{{ $t('settings.notePreviewsDescription') }}</p>
            </div>
            <USwitch
              :model-value="me?.note_previews"
              :aria-label="$t('settings.notePreviews')"
              @update:model-value="changeNotePreviews"
            />
          </li>
        </ul>
        <template v-if="has('graphLinks')">
          <h3 class="mt-6 mb-2 text-xs font-medium text-muted">{{ $t('common.graph') }}</h3>
          <!-- The kinds of lines, under the main switch: a line shows when both are on. -->
          <ul class="divide-y divide-default rounded-lg border border-default">
            <li v-if="has('graphTags')" class="flex flex-wrap items-center gap-4 py-3 px-4">
              <div class="flex-1 basis-48">
                <p class="text-sm">{{ $t('settings.graphTags') }}</p>
                <p class="text-xs text-muted">{{ $t('settings.graphTagsDescription') }}</p>
              </div>
              <USwitch
                :model-value="me?.graph_tags"
                :aria-label="$t('settings.graphTags')"
                @update:model-value="(next: boolean) => changeGraph({ graph_tags: next })"
              />
            </li>
            <li class="flex flex-wrap items-center gap-4 py-3 px-4">
              <div class="flex-1 basis-48">
                <p class="text-sm">{{ $t('settings.graphLinks') }}</p>
                <p class="text-xs text-muted">{{ $t('settings.graphLinksDescription') }}</p>
              </div>
              <USwitch
                :model-value="me?.graph_links"
                :aria-label="$t('settings.graphLinks')"
                @update:model-value="(next: boolean) => changeGraph({ graph_links: next })"
              />
            </li>
            <li class="flex flex-wrap items-center gap-4 py-3 ps-8 pe-4">
              <div class="flex-1 basis-48">
                <p class="text-sm">{{ $t('settings.graphNoteLinks') }}</p>
                <p class="text-xs text-muted">{{ $t('settings.graphNoteLinksDescription') }}</p>
              </div>
              <USwitch
                :model-value="me?.graph_note_links"
                :disabled="!me?.graph_links"
                :aria-label="$t('settings.graphNoteLinks')"
                @update:model-value="(next: boolean) => changeGraph({ graph_note_links: next })"
              />
            </li>
            <li class="flex flex-wrap items-center gap-4 py-3 ps-8 pe-4">
              <div class="flex-1 basis-48">
                <p class="text-sm">{{ $t('settings.graphTagLinks') }}</p>
                <p class="text-xs text-muted">{{ $t('settings.graphTagLinksDescription') }}</p>
              </div>
              <USwitch
                :model-value="me?.graph_tag_links"
                :disabled="!me?.graph_links"
                :aria-label="$t('settings.graphTagLinks')"
                @update:model-value="(next: boolean) => changeGraph({ graph_tag_links: next })"
              />
            </li>
          </ul>
        </template>
      </section>

      <section v-if="show('content')">
        <SettingsHeading id="content" />
        <ul class="divide-y divide-default rounded-lg border border-default">
          <li class="flex flex-wrap items-center gap-4 px-4 py-3">
            <div class="flex-1 basis-48">
              <p class="text-sm">{{ $t('settings.afterMerge') }}</p>
              <p class="text-xs text-muted">{{ $t('settings.afterMergeDescription') }}</p>
            </div>
            <USelectMenu
              :model-value="me?.after_merge"
              :items="afterMerges"
              value-key="value"
              :search-input="false"
              :aria-label="$t('settings.afterMerge')"
              class="w-56"
              @update:model-value="changeAfterMerge"
            />
          </li>
        </ul>
        <SettingsSnippets class="mt-3" />
        <template v-if="has('savedSearches')">
          <ul class="mt-3 divide-y divide-default rounded-lg border border-default">
            <li class="flex flex-wrap items-center gap-4 px-4 py-3">
              <div class="flex-1 basis-48">
                <p class="text-sm">{{ $t('settings.savedSearches') }}</p>
                <p class="text-xs text-muted">{{ $t('settings.savedSearchesDescription') }}</p>
              </div>
              <UButton
                :label="$t('search.saved.add')"
                :ui="{ label: 'max-sm:sr-only' }"
                :icon="icons.noteAdd"
                color="neutral"
                variant="outline"
                :disabled="!me"
                @click="addSavedSearch()"
              />
              <UButton
                :label="$t('search.saved.addGroup')"
                :ui="{ label: 'max-sm:sr-only' }"
                :icon="icons.folderAdd"
                color="neutral"
                variant="outline"
                :disabled="!me"
                @click="addSavedGroup()"
              />
            </li>
            <SavedSearchSettingsRow v-for="search in me?.saved_searches" :key="search.id" :search="search" />
            <li v-if="me && !me.saved_searches.length" class="px-4 py-3 text-xs text-muted">
              {{ $t('settings.savedSearchesEmpty') }}
            </li>
          </ul>
        </template>
        <template v-if="showLinks">
          <h3 class="mt-6 text-xs font-medium text-muted">{{ $t('settings.sections.links') }}</h3>
          <p class="mb-2 text-xs text-muted">{{ $t('settings.sections.linksDescription') }}</p>
          <ul class="divide-y divide-default rounded-lg border border-default">
            <li v-for="(link, index) in brokenLinks" :key="index">
              <NuxtLink :to="`/notes/${link.note_id}`" class="flex items-center gap-3 px-4 py-2 hover:bg-elevated/50">
                <UIcon :name="icons.note" class="size-4 shrink-0 text-muted" />
                <div class="min-w-0 flex-1">
                  <p class="truncate text-sm">{{ link.target }}</p>
                  <p class="truncate text-xs text-muted">{{ link.note_path }}</p>
                </div>
                <UBadge
                  :label="$t(`settings.linkKinds.${link.kind}`)"
                  :color="linkColors[link.kind]"
                  variant="subtle"
                />
              </NuxtLink>
            </li>
            <li v-if="brokenLinks && !brokenLinks.length" class="px-4 py-3 text-xs text-muted">
              {{ $t('settings.linksEmpty') }}
            </li>
          </ul>
        </template>
      </section>

      <section v-if="show('applications')">
        <SettingsHeading id="applications" />
        <SettingsApiTokens />
      </section>

      <section v-if="show('data')">
        <SettingsHeading id="data" />
        <ul class="divide-y divide-default rounded-lg border border-default">
          <li class="flex flex-wrap items-center gap-4 px-4 py-3">
            <div class="flex-1 basis-48">
              <p class="text-sm">{{ $t('settings.export') }}</p>
              <p class="text-xs text-muted">{{ $t('settings.exportDescription') }}</p>
            </div>
            <UButton
              :label="$t('settings.export')"
              :ui="{ label: 'max-sm:sr-only' }"
              :icon="icons.export"
              color="neutral"
              variant="outline"
              :href="exportURL"
              download
            />
          </li>
          <li class="flex flex-wrap items-center gap-4 px-4 py-3">
            <div class="flex-1 basis-48">
              <p class="text-sm">{{ $t('settings.import') }}</p>
              <p class="text-xs text-muted">{{ $t('settings.importDescription') }}</p>
            </div>
            <UButton
              :label="$t('settings.import')"
              :ui="{ label: 'max-sm:sr-only' }"
              :icon="icons.import"
              color="neutral"
              variant="outline"
              @click="importNotes()"
            />
          </li>
          <li class="flex flex-wrap items-center gap-4 px-4 py-3">
            <div class="flex-1 basis-48">
              <p class="text-sm">{{ $t('settings.retention') }}</p>
              <p class="text-xs text-muted">{{ $t('settings.retentionDescription') }}</p>
            </div>
            <USelectMenu
              :model-value="me?.trash_retention_days"
              :items="retentions"
              value-key="value"
              :search-input="false"
              :aria-label="$t('settings.retention')"
              class="w-56"
              @update:model-value="changeRetention"
            />
          </li>
        </ul>
        <h3 class="mt-6 mb-2 text-xs font-medium text-muted">{{ $t('settings.sections.storage') }}</h3>
        <div class="rounded-lg border border-default">
          <div
            v-if="files && stats"
            class="space-y-3 px-4 py-3"
            :class="{ 'border-b border-default': pagedFiles.length }"
          >
            <p class="text-sm">
              {{ $t('settings.storageUsed', { size: fileSize(total, locale) }) }}
            </p>
            <div class="flex h-3 gap-0.5 overflow-hidden rounded-full bg-elevated">
              <div v-if="stats.size" class="bg-inverted" :style="{ width: `${(stats.size / total) * 100}%` }" />
              <div
                v-for="{ kind, size } in kinds"
                :key="kind"
                :class="kindStyles[kind].color"
                :style="{ width: `${(size / total) * 100}%` }"
              />
            </div>
            <div class="flex flex-wrap gap-x-2 gap-y-1 text-xs" :role="has('storageFiles') ? 'tablist' : undefined">
              <component
                :is="has('storageFiles') ? 'button' : 'span'"
                v-for="tab in storageTabs"
                :key="tab.id"
                :type="has('storageFiles') ? 'button' : undefined"
                :role="has('storageFiles') ? 'tab' : undefined"
                :aria-selected="has('storageFiles') ? storageTab === tab.id : undefined"
                class="flex items-center gap-1.5 rounded-md px-1.5 py-0.5"
                :class="{
                  'hover:bg-elevated/50': has('storageFiles'),
                  'bg-elevated': has('storageFiles') && storageTab === tab.id,
                }"
                @click="has('storageFiles') && (storageTab = tab.id)"
              >
                <span class="size-2 rounded-full" :class="tab.color" />
                {{ tab.label }}
                <span class="text-muted">{{ tab.count }} · {{ fileSize(tab.size, locale) }}</span>
              </component>
            </div>
          </div>
          <p v-if="files && !files.length" class="px-4 pb-3 text-xs text-muted">
            {{ $t('settings.storageEmpty') }}
          </p>
          <ul v-if="pagedFiles.length" class="divide-y divide-default">
            <li v-for="file in pagedFiles" :key="file.id">
              <component
                :is="fileKind(file.content_type) === 'images' ? 'button' : 'div'"
                :type="fileKind(file.content_type) === 'images' ? 'button' : undefined"
                :aria-expanded="fileKind(file.content_type) === 'images' ? openFile === file.id : undefined"
                class="flex w-full items-center gap-3 px-4 py-2 text-start"
                :class="{ 'transition-colors hover:bg-elevated/50': fileKind(file.content_type) === 'images' }"
                @click="
                  fileKind(file.content_type) === 'images' && (openFile = openFile === file.id ? undefined : file.id)
                "
              >
                <UIcon
                  :name="kindStyles[fileKind(file.content_type)].icon"
                  class="size-4 shrink-0"
                  :class="openFile === file.id ? 'text-primary' : 'text-muted'"
                />
                <p class="min-w-0 flex-1 truncate text-sm">{{ file.name || $t('settings.unnamedFile') }}</p>
                <span class="shrink-0 text-xs text-muted">{{ fileSize(file.size, locale) }}</span>
              </component>
              <div v-if="openFile === file.id" class="flex justify-center border-t border-default bg-elevated/25 p-3">
                <img
                  :src="imageSrc(`/api/files/${file.id}`, apiBase)"
                  :alt="file.name"
                  class="max-h-80 rounded-md object-contain"
                />
              </div>
            </li>
          </ul>
          <div v-if="tabFiles.length > filesPerPage" class="flex justify-center border-t border-default px-4 py-2">
            <UPagination v-model:page="filesPage" :total="tabFiles.length" :items-per-page="filesPerPage" size="sm" />
          </div>
        </div>
        <!-- Each section keeps what cannot be undone at its bottom, apart. -->
        <h3 class="mt-6 mb-2 text-xs font-medium text-error">{{ $t('settings.danger') }}</h3>
        <div class="flex flex-wrap items-center gap-4 rounded-lg border border-error/25 bg-error/5 px-4 py-3">
          <div class="flex-1 basis-48">
            <p class="text-sm">{{ $t('settings.deleteData') }}</p>
            <p class="text-xs text-muted">{{ $t('settings.deleteDataDescription') }}</p>
          </div>
          <UButton :label="$t('common.delete')" color="error" variant="ghost" :disabled="!me" @click="deleteData" />
        </div>
      </section>

      <section v-if="showAccounts">
        <SettingsHeading id="accounts" />
        <UInput
          v-model="accountSearch"
          :placeholder="$t('settings.searchAccount')"
          :icon="icons.search"
          class="mb-3 w-full"
        />
        <div class="rounded-lg border border-default">
          <UTable :data="pagedAccounts" :columns="accountColumns" :ui="{ root: 'rounded-lg' }">
            <template #name-cell="{ row }">
              <span class="flex items-center gap-2">
                {{ row.original.name }}
                <UBadge v-if="row.original.admin" :label="$t('settings.admin')" size="sm" variant="subtle" />
                <UBadge
                  v-if="row.original.id === me?.id"
                  :label="$t('settings.you')"
                  size="sm"
                  color="neutral"
                  variant="subtle"
                />
              </span>
            </template>
            <template #created_at-cell="{ row }">
              <span class="text-xs text-muted">{{ new Date(row.original.created_at).toLocaleDateString(locale) }}</span>
            </template>
            <template #actions-cell="{ row }">
              <div class="text-right">
                <UButton
                  v-if="row.original.id !== me?.id"
                  :icon="icons.resetPassword"
                  :aria-label="$t('settings.reset')"
                  color="neutral"
                  variant="ghost"
                  size="sm"
                  @click="resetPassword(row.original)"
                />
                <UButton
                  v-if="row.original.id !== me?.id"
                  :icon="icons.delete"
                  :aria-label="$t('common.delete')"
                  color="error"
                  variant="ghost"
                  size="sm"
                  @click="deleteAccount(row.original)"
                />
              </div>
            </template>
          </UTable>
          <p v-if="accounts && !foundAccounts.length" class="px-4 py-3 text-xs text-muted">
            {{ $t('settings.accountsEmpty') }}
          </p>
          <div
            v-if="foundAccounts.length > accountsPerPage"
            class="flex justify-center border-t border-default px-4 py-2"
          >
            <UPagination
              v-model:page="accountsPage"
              :total="foundAccounts.length"
              :items-per-page="accountsPerPage"
              size="sm"
            />
          </div>
        </div>

        <div v-if="reset" class="mt-2 flex flex-wrap items-center gap-3 rounded-lg border border-default px-4 py-2">
          <UIcon :name="icons.resetPassword" class="size-4 shrink-0 text-muted" />
          <span class="shrink-0 text-xs text-muted">{{ $t('settings.newPassword', { name: reset.name }) }}</span>
          <UInput
            :model-value="reset.password"
            readonly
            size="sm"
            class="min-w-0 flex-1 basis-64"
            :aria-label="$t('settings.newPassword', { name: reset.name })"
          >
            <template #trailing>
              <UButton
                :icon="icons.copy"
                :aria-label="$t('settings.copyPassword')"
                color="neutral"
                variant="link"
                size="sm"
                @click="copyPassword(reset.password)"
              />
            </template>
          </UInput>
        </div>

        <!-- Folded, and reduced to the Invite button without a pending invitation: the accounts stay the one list. -->
        <UCollapsible v-if="invites?.length" v-model:open="invitesOpen" class="mt-2">
          <template #default="{ open }">
            <div class="flex flex-wrap items-center gap-4 py-3">
              <UButton
                :label="$t('settings.invites', { count: invites?.length ?? 0 })"
                :trailing-icon="open ? icons.chevronUp : icons.chevronDown"
                color="neutral"
                variant="ghost"
                size="xs"
                class="-ml-2"
              />
              <!-- click.stop, the slot of a collapsible folding it on any click. -->
              <UButton
                :label="$t('settings.invite')"
                :ui="{ label: 'max-sm:sr-only' }"
                :icon="icons.invite"
                :loading="inviting"
                color="neutral"
                variant="outline"
                class="ml-auto"
                @click.stop="invite"
              />
            </div>
          </template>
          <template #content>
            <p class="mt-2 mb-2 text-xs text-muted">{{ $t('settings.invitesDescription') }}</p>
            <ul class="divide-y divide-default rounded-lg border border-default">
              <li v-for="pending in invites" :key="pending.id" class="flex flex-wrap items-center gap-3 px-4 py-2">
                <UIcon :name="icons.invite" class="size-4 shrink-0 text-muted" />
                <span class="shrink-0 text-xs text-muted">
                  {{ $t('settings.inviteExpires', { date: new Date(pending.expires_at).toLocaleDateString(locale) }) }}
                </span>
                <!-- An invitation made before the token was kept has none: its row only expires and revokes. -->
                <UInput
                  v-if="pending.token"
                  :model-value="inviteLink(pending.token)"
                  readonly
                  size="sm"
                  class="min-w-0 flex-1 basis-64"
                  :aria-label="$t('settings.inviteLink')"
                >
                  <template #trailing>
                    <UButton
                      :icon="icons.copy"
                      :aria-label="$t('settings.copyInvite')"
                      color="neutral"
                      variant="link"
                      size="sm"
                      @click="copyInvite(pending.token)"
                    />
                  </template>
                </UInput>
                <UButton
                  :label="$t('settings.revoke')"
                  color="error"
                  variant="ghost"
                  size="sm"
                  class="ml-auto"
                  @click="revokeInvite(pending.id)"
                />
              </li>
            </ul>
          </template>
        </UCollapsible>
        <div v-else class="mt-2 flex justify-end py-3">
          <UButton
            :label="$t('settings.invite')"
            :ui="{ label: 'max-sm:sr-only' }"
            :icon="icons.invite"
            :loading="inviting"
            color="neutral"
            variant="outline"
            @click="invite"
          />
        </div>
      </section>
    </div>
  </AppPage>
</template>
