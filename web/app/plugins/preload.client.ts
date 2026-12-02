// Preloads the notes to read offline (#264) when the app opens and when the network comes back; session.ts after a login.
export default defineNuxtPlugin(() => {
  const baseURL = useRuntimeConfig().public.apiBase;
  const recent = useOfflineNotes();
  const slow = useSlowNetwork();
  const preload = () => preloadNotes(baseURL, recent.value, () => slow.value);
  window.addEventListener('online', preload);
  watch(recent, preload); // A larger choice reads its notes now.
  void preload();
});
