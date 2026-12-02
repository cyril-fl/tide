import type { ToastProps } from '@nuxt/ui';
import type { FetchError, FetchOptions } from 'ofetch';

type ApiOptions = FetchOptions<'json'> & {
  /** What the toast says on a 409, the API's messages being in English: one text, or one per part of the API's message. */
  conflict?: string | Record<string, string>;
  /** The buttons of the toast on a 409. */
  conflictActions?: ToastProps['actions'];
  /** What the toast says on a 400, by part of the API's message. */
  invalid?: Record<string, string>;
  /** What the toast says on a 413, the limit of this call; a general text otherwise. */
  tooLarge?: string;
  /** The page shows the error itself: always, or for these statuses. */
  quiet?: boolean | number[];
};

function errorMessage(
  error: FetchError,
  t: (key: string) => string,
  { conflict, invalid, tooLarge }: ApiOptions,
): string {
  if (!error.status) return t('api.down');
  if (error.status === 413) return tooLarge ?? t('api.tooLarge');
  const message: string = error.data?.error ?? t('api.failed');
  const texts = { 400: invalid, 403: { 'plan of this account': t('api.notInPlan') }, 409: conflict }[error.status];
  if (!texts) return message;
  if (typeof texts === 'string') return texts;
  return Object.entries(texts).find(([part]) => message.includes(part))?.[1] ?? message;
}

/** No answer for this long: the call fails like a lost connection, and the page leaves its loading state. */
export const API_TIMEOUT = 10_000;
/** The timeout of the calls that work over the whole account (search, graph, replace, purge). */
export const API_SLOW = 60_000;
/** The tries of a GET that timed out or met a lost connection or a gateway error; a write is never sent twice. */
const GET_TRIES = 2;
const RETRY_DELAY = 1_000;

/** Set by a call that met no answer (timeout, lost connection), cleared by the next answer: the layout tells it. */
export const useSlowNetwork = () => useState('slow-network', () => false);

/** Names this tab in its writes (the Tide-Client header): the API's live stream sends them back, useLiveChanges skips its own. */
export const CLIENT_ID = Math.random().toString(36).slice(2);

/** Tells the user a call failed, as useApi and useUpload do: the login page without a session, else a toast. */
function useFailure() {
  const toast = useToast();
  const { t } = useI18n();
  const route = useRoute();
  const nuxtApp = useNuxtApp();

  return async function fail(
    error: FetchError,
    { quiet, ...texts }: Pick<ApiOptions, 'conflict' | 'invalid' | 'tooLarge' | 'quiet'>,
    toastProps?: Partial<ToastProps>,
  ) {
    if (error.status === 401 && route.path !== '/login') {
      await nuxtApp.callHook('session:changed');
      await navigateTo({ path: '/login', query: { redirect: route.fullPath } });
    } else if (quiet !== true && !(Array.isArray(quiet) && quiet.includes(error.status ?? 0))) {
      toast.add({ title: errorMessage(error, t, texts), color: 'error', ...toastProps });
    }
  };
}

/** Calls the Go API and tells the user when it fails; without a session, opens the login page. */
export function useApi() {
  const fail = useFailure();
  const baseURL = useRuntimeConfig().public.apiBase;
  const slow = useSlowNetwork();

  return async function api<T>(
    path: string,
    { conflict, conflictActions, invalid, tooLarge, quiet, timeout = API_TIMEOUT, ...options }: ApiOptions = {},
  ): Promise<T> {
    const get = (options.method ?? 'GET').toUpperCase() === 'GET';
    for (let tries = get ? GET_TRIES : 1; ; tries--) {
      try {
        // include: in development the API is on another port, and its session cookie must go along.
        // retry false: ofetch's retry reuses the signal its timeout aborted, the loop here retries instead.
        const result = await $fetch<T>(path, {
          baseURL,
          credentials: 'include',
          headers: { 'Tide-Client': CLIENT_ID },
          ...options,
          timeout,
          retry: false,
        } as object);
        slow.value = false;
        return result;
      } catch (error) {
        const status = (error as FetchError).status;
        if (tries > 1 && (!status || status >= 502)) {
          await new Promise((resolve) => setTimeout(resolve, RETRY_DELAY));
          continue;
        }
        // Offline: the layout's badge says it once, not a toast per call; online, no answer means a slow network.
        const offline = !status && !navigator.onLine;
        if (!status && !offline) slow.value = true;
        if (!offline) {
          await fail(
            error as FetchError,
            { conflict, invalid, tooLarge, quiet },
            status === 409 && conflictActions ? { actions: conflictActions, duration: 0 } : undefined,
          );
        }
        throw error;
      }
    }
  };
}

type UploadOptions = Pick<ApiOptions, 'conflict' | 'invalid' | 'tooLarge' | 'quiet'> & {
  body: XMLHttpRequestBodyInit;
  headers?: Record<string, string>;
  query?: Record<string, string>;
  /** The bytes sent so far, of total; loaded === total once the server has it all and works on it. */
  onProgress?: (loaded: number, total: number) => void;
  signal?: AbortSignal;
};

/** No byte sent for this long: the connection is taken for lost and the upload stopped. */
export const UPLOAD_STALL = 30_000;

/** The error of an upload stopped by its signal (the user) or by UPLOAD_STALL, never shown as a toast. */
export class UploadStopped extends Error {
  constructor(readonly stalled: boolean) {
    super(stalled ? 'stalled' : 'aborted');
  }
}

/**
 * Sends a big body to the API with its progress, which fetch cannot give, and the errors of useApi. It stops when no
 * byte goes out for UPLOAD_STALL (a lost connection), or on signal, throwing UploadStopped: the caller tells why.
 */
export function useUpload() {
  const toast = useToast();
  const { t } = useI18n();
  const fail = useFailure();
  const baseURL = useRuntimeConfig().public.apiBase;

  return function upload<T>(
    path: string,
    { body, headers, query, onProgress, signal, quiet, ...texts }: UploadOptions,
  ) {
    return new Promise<T>((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      const url = new URL(path, baseURL || window.location.origin);
      for (const [key, value] of Object.entries(query ?? {})) url.searchParams.set(key, value);
      xhr.open('POST', url);
      xhr.withCredentials = true;
      for (const [key, value] of Object.entries(headers ?? {})) xhr.setRequestHeader(key, value);
      xhr.responseType = 'json';

      let stalled = false;
      let timer: ReturnType<typeof setTimeout> | undefined;
      // Reset at each progress; cleared once all is sent: the server's work has no byte to show.
      const watch = () => {
        clearTimeout(timer);
        timer = setTimeout(() => {
          stalled = true;
          xhr.abort();
        }, UPLOAD_STALL);
      };
      xhr.upload.onprogress = (event) => {
        watch();
        onProgress?.(event.loaded, event.total);
      };
      xhr.upload.onload = () => clearTimeout(timer);
      const stop = () => xhr.abort();
      signal?.addEventListener('abort', stop);
      const done = () => {
        clearTimeout(timer);
        signal?.removeEventListener('abort', stop);
      };

      xhr.onabort = () => {
        done();
        reject(new UploadStopped(stalled));
      };
      xhr.onerror = () => {
        done();
        if (quiet !== true) toast.add({ title: t('api.down'), color: 'error' });
        reject(new Error('network'));
      };
      xhr.onload = async () => {
        done();
        if (xhr.status < 400) return resolve(xhr.response as T);
        // Shaped like useApi's error: the caller reads its status.
        const error = Object.assign(new Error(String(xhr.status)), { status: xhr.status, data: xhr.response });
        await fail(error, { quiet, ...texts });
        reject(error);
      };
      watch();
      xhr.send(body);
    });
  };
}
