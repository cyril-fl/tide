<script setup lang="ts">
const { icons } = useIcons();
const { logout } = useSession();
const { data: me } = useMe();
</script>

<template>
  <section>
    <h2 class="mb-1 text-sm font-semibold">{{ $t('account.session') }}</h2>
    <div class="flex flex-wrap items-center gap-4 py-3">
      <p class="min-w-0 flex-1 truncate text-sm">
        {{ $t('settings.loggedInAs') }} <span class="font-medium">{{ me?.name }}</span>
      </p>
      <UButton
        :label="$t('settings.logout')"
        :ui="{ label: 'max-sm:sr-only' }"
        :icon="icons.logout"
        color="neutral"
        variant="outline"
        @click="logout"
      />
    </div>
  </section>
</template>
