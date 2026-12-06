// The note history and the merge of copies, a layer of its own (#320): Nuxt 4 loads every layer of layers/ by itself, its keys merged into the app's.
export default defineNuxtConfig({
  i18n: {
    locales: [
      { code: 'fr', file: 'fr.json' },
      { code: 'en', file: 'en.json' },
    ],
  },
});
