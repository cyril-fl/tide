// The settings and account pages, a layer of their own (#331): Nuxt 4 loads every layer of layers/ by itself, its keys merged into the app's.
export default defineNuxtConfig({
  i18n: {
    locales: [
      { code: 'fr', file: 'fr.json' },
      { code: 'en', file: 'en.json' },
    ],
  },
});
