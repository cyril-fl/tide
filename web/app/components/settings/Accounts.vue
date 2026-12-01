<script setup lang="ts">
import type { TableColumn } from '@nuxt/ui';
import type { Account, Invite } from '~/types/items';

const { icons } = useIcons();
const { t, locale } = useI18n();
const api = useApi();
const toast = useToast();
const { data: me } = useMe();
const { confirm } = useDialogs();

// The accounts of the server, for an admin only: read where the section shows, which alone mounts this component.
const { data: accounts, refresh: refreshAccounts } = useLazyAsyncData('accounts', () => api<Account[]>('/api/users'));
const { data: invites, refresh: refreshInvites } = useLazyAsyncData('invites', () => api<Invite[]>('/api/invites'));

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
</script>

<template>
  <section>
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
      <div v-if="foundAccounts.length > accountsPerPage" class="flex justify-center border-t border-default px-4 py-2">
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
</template>
