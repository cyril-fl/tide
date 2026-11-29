// A login, a signup, a logout or a session gone (a 401) calls session:changed: nothing read for the account before may be shown after.
declare module '#app' {
  interface RuntimeNuxtHooks {
    'session:changed': () => void | Promise<void>;
  }
}

export default defineNuxtPlugin((nuxtApp) => {
  nuxtApp.hook('session:changed', async () => {
    clearNuxtData();
    // The graph's layout, kept in the browser before the server laid it out (#153): it names the account's notes and tags.
    indexedDB.deleteDatabase('notes-graph');
    await globalThis.caches?.delete('files'); // The images the service worker kept (#263); the app's shell stays.
  });
});
