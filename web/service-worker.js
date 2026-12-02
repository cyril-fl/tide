// The service worker of the generated app (#263), written to .output/public/sw.js by the hook of nuxt.config.ts,
// which puts VERSION and SHELL (the files of the build) before this code. It keeps the app's shell, the images and the
// last answer of the API's reads (#264), given only when the network does not answer.
/* global VERSION, SHELL */

const SHELL_CACHE = `shell-${VERSION}`;
// Emptied at logout (useLogout): the images are the account's. An id never changes its bytes: kept until then.
const FILES_CACHE = 'files';
// The last answer of each GET /api read, network first. Emptied at logout too.
const API_CACHE = 'api';
// Network only: the live stream, the download, and the reads with free parameters or over the whole account.
const NETWORK_ONLY =
  /^\/api\/(events|export|search|graph|notes\/duplicates|links\/broken)(\/|$)|^\/api\/notes\/[^/]+\/graph$/;
// The app shares its origin with the server (tide-server serve --web): these paths are the server's, never a page.
const SERVER = /^\/(api|mcp|oauth|authorize|token|register|\.well-known)(\/|$)/;
// Content-hashed names: a file of the previous version with the same name has the same bytes.
const HASHED = /^\/(_nuxt|_fonts)\//;

self.addEventListener('install', (event) => {
  event.waitUntil(
    (async () => {
      const cache = await caches.open(SHELL_CACHE);
      await Promise.all(
        SHELL.map(async (path) => {
          const kept = HASHED.test(path) && (await caches.match(path));
          // reload: 200.html from the server, not the browser's copy of the previous version.
          await (kept ? cache.put(path, kept) : cache.add(new Request(path, { cache: 'reload' })));
        }),
      );
      // The next visit gets the new version: a page already open keeps the code it loaded.
      await self.skipWaiting();
    })(),
  );
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    (async () => {
      const stale = (await caches.keys()).filter((name) => ![SHELL_CACHE, FILES_CACHE, API_CACHE].includes(name));
      await Promise.all(stale.map((name) => caches.delete(name)));
      await self.clients.claim();
    })(),
  );
});

self.addEventListener('fetch', (event) => {
  const { request } = event;
  const url = new URL(request.url);
  if (request.method !== 'GET' || url.origin !== self.location.origin) return;
  if (url.pathname.startsWith('/api/files/')) return event.respondWith(file(request));
  if (url.pathname.startsWith('/api/') && !NETWORK_ONLY.test(url.pathname)) return event.respondWith(read(request));
  if (SERVER.test(url.pathname)) return;
  // Every page of the app is the same shell, its router shows the route (200.html, as the server answers).
  const path = SHELL.includes(url.pathname) ? url.pathname : request.mode === 'navigate' ? '/200.html' : null;
  if (path) event.respondWith(cached(path, request));
});

async function cached(path, request) {
  return (await caches.match(path, { cacheName: SHELL_CACHE })) ?? fetch(request);
}

async function file(request) {
  const cache = await caches.open(FILES_CACHE);
  const hit = await cache.match(request);
  if (hit) return hit;
  const response = await fetch(request);
  // 200 only: a 401, a 404 or a partial answer must be asked again.
  if (response.status === 200) await cache.put(request, response.clone());
  return response;
}

async function read(request) {
  try {
    const response = await fetch(request);
    // 200 only: an error is never given back in place of the network's.
    if (response.status === 200) await (await caches.open(API_CACHE)).put(request, response.clone());
    return response;
  } catch (error) {
    return (await caches.match(request, { cacheName: API_CACHE })) ?? Promise.reject(error);
  }
}
