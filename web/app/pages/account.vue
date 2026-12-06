<template>
  <AppPage
    :title="$t('account.title')"
    :crumbs="[
      { label: $t('common.notes'), to: '/' },
      { label: $t('common.settings'), to: '/settings' },
    ]"
  >
    <div class="space-y-8 p-4 sm:p-8">
      <AccountProfile />
      <AccountPassword />
      <AccountData />
      <AccountSession />
      <AccountDelete />
    </div>
  </AppPage>
</template>
