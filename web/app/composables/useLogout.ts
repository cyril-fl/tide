/** Logs this device out, then opens the login page. */
export function useLogout() {
  const api = useApi();
  const nuxtApp = useNuxtApp();

  return async function logout() {
    await api('/api/logout', { method: 'POST' });
    await nuxtApp.callHook('session:changed');
    await navigateTo('/login');
  };
}
