// A note saved calls note:changed with its id, a change across notes (a tag renamed or deleted, a replace, an import, the data deleted) without one: the lists, the sidebar and the search read again, and a view
// holding the note in a plain ref (the preview) hooks it to read it again too.
declare module '#app' {
  interface RuntimeNuxtHooks {
    'note:changed': (id?: string) => void | Promise<void>;
  }
}

export default defineNuxtPlugin((nuxtApp) => {
  nuxtApp.hook('note:changed', () => refreshNuxtData());
});
