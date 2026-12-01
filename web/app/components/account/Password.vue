<script setup lang="ts">
import type { FetchError } from 'ofetch';

const { t } = useI18n();
const api = useApi();
const toast = useToast();

const current = ref('');
const next = ref('');

async function changePassword() {
  try {
    await api('/api/me/password', { method: 'PATCH', body: { current: current.value, new: next.value }, quiet: true });
  } catch (error) {
    if ((error as FetchError).status === 429) {
      toast.add({ title: t('api.tooManyTries', { wait: retryWait(error as FetchError) }), color: 'error' });
      return;
    }
    // The API's messages are in English: the two the user can fix are said here.
    const message: string = (error as FetchError).data?.error ?? '';
    const key = message.includes('current password')
      ? 'account.wrongPassword'
      : message.includes('characters')
        ? 'account.shortPassword'
        : 'api.failed';
    toast.add({ title: t(key), color: 'error' });
    return;
  }
  current.value = next.value = '';
  toast.add({ title: t('account.passwordChanged'), color: 'success' });
}
</script>

<template>
  <section>
    <h2 class="mb-1 text-sm font-semibold">{{ $t('account.password') }}</h2>
    <p class="mb-3 text-xs text-muted">{{ $t('account.passwordDescription') }}</p>
    <form class="flex flex-wrap items-end gap-4" @submit.prevent="changePassword">
      <UFormField :label="$t('account.currentPassword')">
        <UInput v-model="current" type="password" autocomplete="current-password" class="w-56" />
      </UFormField>
      <UFormField :label="$t('account.newPassword')">
        <UInput v-model="next" type="password" autocomplete="new-password" class="w-56" />
      </UFormField>
      <UButton
        type="submit"
        :label="$t('account.changePassword')"
        color="neutral"
        variant="outline"
        :disabled="!current || !next"
      />
    </form>
  </section>
</template>
