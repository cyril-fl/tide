// A login, a signup, a logout or a session gone (a 401) calls session:changed: nothing read for the account before may be shown after.
declare module '#app' {
  interface RuntimeNuxtHooks {
    'session:changed': () => void | Promise<void>;
  }
}

export default defineNuxtPlugin((nuxtApp) => {
  const baseURL = useRuntimeConfig().public.apiBase;
  const slow = useSlowNetwork();
  nuxtApp.hook('session:changed', async () => {
    clearNuxtData();
    // The graph's layout, kept in the browser before the server laid it out (#153): it names the account's notes and tags.
    indexedDB.deleteDatabase('notes-graph');
    forgetDrafts(); // The notes' texts not sent yet (#265).
    // The images and the API's reads the service worker kept (#263, #264); the app's shell stays.
    await Promise.all(['files', 'api'].map((name) => globalThis.caches?.delete(name)));
    // Once emptied: a login preloads the new account's notes (#264), a logout reads nothing.
    void preloadNotes(baseURL, useOfflineNotes().value, () => slow.value);
  });
});
