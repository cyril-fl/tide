// The service worker opens the app offline (#263). Only nuxt generate writes sw.js: elsewhere (nuxt build) the
// registration fails, and the app works as without it.
export default defineNuxtPlugin(() => {
  if (!import.meta.dev && 'serviceWorker' in navigator) navigator.serviceWorker.register('/sw.js').catch(() => {});
});
