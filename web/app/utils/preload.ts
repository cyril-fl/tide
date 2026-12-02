import type { Pinned, Recent } from '~/types/items';

/** Notes read at once: the preload must not hold up the page's own calls. */
const AT_ONCE = 4;
let running = false;

/**
 * Reads the pinned notes and the `recent` last changed ones by the note page's route, so the service worker keeps them
 * for offline (#264). Nothing when off (0), without a service worker (nuxt dev) or on a slow network, which stops it too.
 */
export async function preloadNotes(baseURL: string, recent: number, slow: () => boolean) {
  const worker = globalThis.navigator?.serviceWorker;
  if (running || !recent || !worker || slow()) return;
  running = true;
  try {
    await worker.ready;
    // Its first visit: the worker claims the page just after it activates.
    if (!worker.controller)
      await new Promise((resolve) => worker.addEventListener('controllerchange', resolve, { once: true }));
    const read = <T>(path: string) => $fetch<T>(path, { baseURL, credentials: 'include', timeout: 10_000 });
    // No session (the login page, a logout): the first call fails, nothing is read.
    // me too: the layout shows nothing without it, and the first visit read it before the worker was there.
    const [pinned, recents] = await Promise.all([
      read<Pinned[]>('/api/pinned'),
      read<Recent[]>(`/api/recent?limit=${recent}`),
      read('/api/me'),
    ]);
    const ids = new Set([...pinned.filter((item) => item.kind === 'note'), ...recents].map((note) => note.id)).values();
    // The workers share one iterator: each takes the next id.
    const work = async () => {
      for (const id of ids) {
        if (slow()) return;
        await read(`/api/notes/${id}`).catch(() => {});
      }
    };
    await Promise.all(Array.from({ length: AT_ONCE }, work));
  } catch {
    // Offline or logged out: the next start or the network's return tries again.
  } finally {
    running = false;
  }
}
