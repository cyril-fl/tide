/**
 * The session of this device: log in, sign up, log out, delete the account. Each tells the pages, which read again what they read without a
 * session, then opens the next page. The login and sign-up errors are thrown, quiet, for the page to word them.
 */
export function useSession() {
  const api = useApi();
  const nuxtApp = useNuxtApp();

  async function enter(path: string, body: object, to: string) {
    await api(path, { method: 'POST', body, quiet: true });
    await nuxtApp.callHook('session:changed');
    await navigateTo(to, { replace: true });
  }

  return {
    login: (name: string, password: string, to = '/') => enter('/api/login', { name, password }, to),
    signup: (name: string, password: string, invite: string) => enter('/api/signup', { name, password, invite }, '/'),
    async logout() {
      await api('/api/logout', { method: 'POST' });
      await nuxtApp.callHook('session:changed');
      await navigateTo('/login');
    },
    // Thrown, quiet: the page words a wrong password or the last admin.
    async deleteAccount(password: string) {
      await api('/api/me', { method: 'DELETE', body: { password }, quiet: true });
      await nuxtApp.callHook('session:changed');
      await navigateTo('/login', { replace: true });
    },
  };
}
