/** Waits this long after a stream refused (a proxy's 502 while the API restarts) before opening it again. */
const REOPEN_DELAY = 5_000;

/**
 * Reads the views again when the account's notes change elsewhere (an agent through the MCP, the CLI, another device):
 * the API's stream of changes, the changes of this tab left out. A burst (a tagging over many notes) reads once.
 */
export function useLiveChanges() {
  const nuxtApp = useNuxtApp();
  const url = `${useRuntimeConfig().public.apiBase}/api/events`;
  const refresh = useDebounceFn(() => nuxtApp.callHook('note:changed'), 300, { maxWait: 2_000 });
  let source: EventSource | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let missed = false;

  function open() {
    source = new EventSource(url, { withCredentials: true });
    source.onmessage = (event) => event.data !== CLIENT_ID && void refresh();
    // Back after a cut (a phone asleep, the API restarted): what changed meanwhile was not told.
    source.onopen = () => missed && void refresh();
    source.onerror = () => {
      missed = true;
      // A network cut reopens on its own; a refused answer closes the stream for good.
      if (source?.readyState === EventSource.CLOSED) timer = setTimeout(open, REOPEN_DELAY);
    };
  }
  onMounted(open);
  onBeforeUnmount(() => {
    clearTimeout(timer);
    source?.close();
  });
}
