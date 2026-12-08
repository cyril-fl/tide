import { writeServiceWorker } from './scripts/serviceWorker.mjs';

export default defineNuxtConfig({
  compatibilityDate: '2025-07-15',
  // The API runs on the loopback and answers the browser directly: no server side here.
  ssr: false,
  modules: ['@nuxt/eslint', '@nuxt/ui', '@vueuse/nuxt', '@nuxtjs/i18n'],
  i18n: {
    strategy: 'no_prefix',
    defaultLocale: 'fr',
    locales: [
      { code: 'fr', file: 'fr.json' },
      { code: 'en', file: 'en.json' },
    ],
    // The cookie keeps the last language chosen: the login page, without an account, shows it too.
    detectBrowserLanguage: { useCookie: true, cookieKey: 'notes-locale' },
  },
  // The keyboard of Android shrinks the page instead of covering it: the caret of the source mode stays in sight (#129).
  // viewport-fit=cover: the page reaches the rounded corners and the home bar, the layout keeps clear of them (safe-area insets).
  app: {
    head: { viewport: 'width=device-width, initial-scale=1, interactive-widget=resizes-content, viewport-fit=cover' },
  },
  // The folders of components/ only sort the files: a component is named by its file alone (scripts/rules.sh).
  components: [{ path: '~/components', pathPrefix: false }],
  css: ['~/assets/css/main.css'],
  // The generated app has no Nuxt icon endpoint: put every icon found in the source in its JavaScript bundle, so
  // Nuxt Icon never needs Iconify's public API when Tide is offline.
  // The scan's default reads no .ts: the icons named in useIcons.ts were fetched at their first use, so missing offline.
  icon: { clientBundle: { scan: { globInclude: ['**/*.{vue,ts}'] } } },
  // prosemirror-search has its own prosemirror-* dependencies: a second copy breaks the decorations of the editor.
  vite: {
    resolve: { dedupe: ['prosemirror-model', 'prosemirror-state', 'prosemirror-view'] },
    // In dev, a dependency Vite first meets at runtime (CodeMirror, loaded with the source mode) reloads the page once
    // bundled, dropping what the page held: the e2e run that met it first failed. The list of what it reported.
    optimizeDeps: {
      include: [
        '@vue/devtools-core',
        'node-diff3',
        '@atlaskit/pragmatic-drag-and-drop/element/adapter',
        '@tiptap/extension-blockquote',
        '@tiptap/extension-code-block-lowlight',
        '@tiptap/extension-list',
        '@tiptap/extension-table',
        '@tiptap/pm/view',
        'katex',
        'lowlight',
        'mermaid',
        'prosemirror-search',
        '@codemirror/commands',
        '@codemirror/lang-markdown',
        '@codemirror/language',
        '@codemirror/search',
        '@codemirror/state',
        '@codemirror/view',
      ],
    },
  },
  runtimeConfig: {
    public: { apiBase: 'http://localhost:8080' },
  },
  hooks: {
    // nuxt generate, the app the server serves, gets its service worker (#263). nuxt build serves its pages from
    // node, no 200.html to keep: no service worker.
    'nitro:init'(nitro) {
      if (nitro.options.static)
        nitro.hooks.hook('compiled', () => writeServiceWorker(nitro.options.output.publicDir, nitro.options.rootDir));
    },
  },
});
