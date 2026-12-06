<script setup lang="ts">
// expected: a text to type before the action is enabled, for what cannot be undone. alternative: a second way out,
// answered 'alternative'. password: the account's password to type, answered instead of true.
const props = defineProps<{
  title: string;
  description?: string;
  action: string;
  expected?: string;
  alternative?: string;
  password?: boolean;
}>();
const emit = defineEmits<{ close: [confirmed?: boolean | 'alternative' | string] }>();

const typed = ref('');
const disabled = computed(
  () => (!!props.expected && typed.value !== props.expected) || (props.password && !typed.value),
);
</script>

<template>
  <UModal
    :title="title"
    :description="description"
    :ui="{ content: 'max-w-sm' }"
    :close="false"
    @update:open="emit('close')"
  >
    <template v-if="expected" #body>
      <UFormField :label="$t('common.typeToConfirm', { text: expected })">
        <UInput v-model="typed" autofocus class="w-full" autocomplete="off" />
      </UFormField>
    </template>
    <template v-else-if="password" #body>
      <form id="confirm-password" @submit.prevent="!disabled && emit('close', typed)">
        <UFormField :label="$t('account.currentPassword')">
          <UInput v-model="typed" type="password" autofocus class="w-full" autocomplete="current-password" />
        </UFormField>
      </form>
    </template>
    <template #footer>
      <div class="flex w-full justify-end gap-2">
        <UButton :label="$t('common.cancel')" color="neutral" variant="ghost" @click="emit('close')" />
        <UButton
          v-if="alternative"
          :label="alternative"
          color="neutral"
          variant="outline"
          @click="emit('close', 'alternative')"
        />
        <UButton :label="action" color="error" :disabled="disabled" @click="emit('close', password ? typed : true)" />
      </div>
    </template>
  </UModal>
</template>
