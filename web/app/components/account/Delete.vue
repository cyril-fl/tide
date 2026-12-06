<script setup lang="ts">
import type { FetchError } from 'ofetch';

const { t } = useI18n();
const toast = useToast();
const { confirmPassword } = useDialogs();
const { deleteAccount } = useSession();

async function remove() {
  const password = await confirmPassword({
    title: t('account.deleteAccount'),
    description: t('account.deleteAccountConfirm'),
    action: t('account.deleteAccount'),
  });
  if (!password) return;
  try {
    await deleteAccount(password);
  } catch (error) {
    const status = (error as FetchError).status;
    if (status === 429) {
      toast.add({ title: t('api.tooManyTries', { wait: retryWait(error as FetchError) }), color: 'error' });
      return;
    }
    const key = status === 400 ? 'account.wrongPassword' : status === 409 ? 'account.lastAdmin' : 'api.failed';
    toast.add({ title: t(key), color: 'error' });
  }
}
</script>

<template>
  <section>
    <h2 class="mb-2 text-sm font-semibold text-error">{{ $t('settings.danger') }}</h2>
    <div class="flex flex-wrap items-center gap-4 rounded-lg border border-error/25 bg-error/5 px-4 py-3">
      <div class="flex-1 basis-48">
        <p class="text-sm">{{ $t('account.deleteAccount') }}</p>
        <p class="text-xs text-muted">{{ $t('account.deleteAccountDescription') }}</p>
      </div>
      <UButton :label="$t('common.delete')" color="error" variant="ghost" @click="remove" />
    </div>
  </section>
</template>
