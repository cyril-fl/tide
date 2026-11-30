<script setup lang="ts">
import type { FetchError } from 'ofetch';

// The page `tide login` links to: a card like the login's, no sidebar.
definePageMeta({ layout: false });

const api = useApi();
const route = useRoute();
const { t } = useI18n();
const { appName } = useAppConfig();

// Without a session its 401 sends to /login, which comes back here with the code.
useMe();

// The code's letters, one box each: what is typed or pasted keeps its letters only, in capitals.
const letters = (text: string) =>
  text
    .toUpperCase()
    .replace(/[^A-Z]/g, '')
    .slice(0, 8)
    .split('');
const boxes = ref(letters(typeof route.query.code === 'string' ? route.query.code : ''));
const pin = computed({
  get: () => boxes.value,
  set: (value: string[]) => (boxes.value = value.map((box) => letters(box).join(''))),
});
const code = computed(() => boxes.value.join(''));
const complete = computed(() => boxes.value.filter(Boolean).length === 8);

// A pasted XXXX-XXXX: the pin input would put its dash in a box and lose the last letter.
function paste(event: ClipboardEvent) {
  event.preventDefault();
  event.stopPropagation();
  boxes.value = letters(event.clipboardData?.getData('text') ?? '');
}
const failure = ref('');
const pending = ref(false);
const decided = ref<'allowed' | 'refused' | null>(null);

async function decide(allow: boolean) {
  pending.value = true;
  failure.value = '';
  try {
    await api('/api/device/approve', { method: 'POST', body: { user_code: code.value, allow }, quiet: true });
    decided.value = allow ? 'allowed' : 'refused';
  } catch (error) {
    const status = (error as FetchError).status;
    failure.value =
      status === 404
        ? t('device.unknownCode')
        : status === 429
          ? t('device.tooManyTries', { wait: retryWait(error as FetchError) })
          : status === 401
            ? ''
            : t('api.down');
  } finally {
    pending.value = false;
  }
}
</script>

<template>
  <main class="flex min-h-dvh items-center justify-center bg-muted p-4">
    <div v-if="decided" class="w-full max-w-xs space-y-2 rounded-xl bg-default p-6" role="status">
      <h1 class="text-xl font-semibold tracking-tight">{{ $t(`device.${decided}`) }}</h1>
      <p class="text-sm text-muted">{{ $t('device.backToTerminal') }}</p>
    </div>
    <form v-else class="w-full max-w-xs space-y-4 rounded-xl bg-default p-6" @submit.prevent="decide(true)">
      <h1 class="text-xl font-semibold tracking-tight">{{ appName }}</h1>
      <p class="text-sm">{{ $t('device.question') }}</p>
      <div @paste.capture="paste">
        <UPinInput
          v-model="pin"
          :length="8"
          :separator="4"
          size="sm"
          autofocus
          otp
          class="font-mono"
          :ui="{ base: 'uppercase' }"
        >
          <template #separator>-</template>
        </UPinInput>
      </div>
      <p v-if="failure" class="text-sm text-error" role="alert">{{ failure }}</p>
      <div class="flex gap-2">
        <UButton
          :label="$t('device.refuse')"
          color="neutral"
          variant="outline"
          block
          class="flex-1"
          :disabled="!complete || pending"
          @click="decide(false)"
        />
        <UButton
          type="submit"
          :label="$t('device.allow')"
          block
          class="flex-1"
          :loading="pending"
          :disabled="!complete"
        />
      </div>
    </form>
  </main>
</template>
