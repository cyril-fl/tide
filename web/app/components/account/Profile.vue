<script setup lang="ts">
import type { User } from '~/types/items';

const { icons } = useIcons();
const { t } = useI18n();
const api = useApi();
const toast = useToast();
const { data: me } = useMe();
const { src: avatarSrc, uploading, file: avatarFile, change: changeAvatar, remove: removeAvatar } = useAvatar();

const name = ref('');
// The name shows as text until its pencil opens the field.
const editing = ref(false);
function editName() {
  name.value = me.value?.name ?? '';
  editing.value = true;
}

async function rename() {
  me.value = await api<User>('/api/me', {
    method: 'PATCH',
    body: { name: name.value },
    conflict: t('account.nameTaken'),
  });
  editing.value = false;
  toast.add({ title: t('account.renamed'), color: 'success' });
}
</script>

<template>
  <section>
    <h2 class="mb-1 text-sm font-semibold">{{ $t('account.profile') }}</h2>
    <ul>
      <li class="flex flex-wrap items-center gap-4 border-b border-muted py-3">
        <UAvatar :src="avatarSrc" :alt="me?.name" size="3xl" />
        <div class="flex-1 basis-48">
          <p class="text-sm">{{ $t('account.avatar') }}</p>
          <p class="text-xs text-muted">{{ $t('account.avatarDescription') }}</p>
        </div>
        <UButton
          v-if="me?.avatar"
          :label="$t('account.removeAvatar')"
          :icon="icons.delete"
          :ui="{ label: 'max-sm:sr-only' }"
          color="neutral"
          variant="ghost"
          @click="removeAvatar"
        />
        <UFileUpload
          v-slot="{ open }"
          v-model="avatarFile"
          accept="image/png,image/jpeg,image/gif,image/webp"
          :dropzone="false"
          @update:model-value="changeAvatar"
        >
          <UButton
            :label="$t('account.chooseAvatar')"
            :ui="{ label: 'max-sm:sr-only' }"
            :icon="icons.avatar"
            color="neutral"
            variant="outline"
            :loading="uploading"
            @click="open()"
          />
        </UFileUpload>
      </li>
      <li class="py-3">
        <form class="flex flex-wrap items-center gap-4" @submit.prevent="rename">
          <div class="flex-1 basis-48">
            <p class="text-sm">{{ $t('account.name') }}</p>
            <p class="text-xs text-muted">{{ $t('account.nameDescription') }}</p>
          </div>
          <div v-if="editing" class="flex items-center gap-1">
            <UInput
              v-model="name"
              autocomplete="username"
              autofocus
              :aria-label="$t('account.name')"
              class="w-56"
              @keydown.esc="editing = false"
            />
            <UButton
              type="submit"
              :icon="icons.current"
              :aria-label="$t('account.save')"
              color="primary"
              variant="ghost"
              :disabled="!name.trim() || name.trim() === me?.name"
            />
            <UButton
              :icon="icons.close"
              :aria-label="$t('common.cancel')"
              color="neutral"
              variant="ghost"
              @click="editing = false"
            />
          </div>
          <template v-else>
            <span class="text-sm">{{ me?.name }}</span>
            <UButton
              :icon="icons.rename"
              :aria-label="$t('common.rename')"
              color="neutral"
              variant="ghost"
              :disabled="!me"
              @click="editName"
            />
          </template>
        </form>
      </li>
    </ul>
  </section>
</template>
