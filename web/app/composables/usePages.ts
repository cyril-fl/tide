import type { Item } from '~/types/items';

// Items read at once: about 40 KB, where a folder of 48,000 notes was 9 MB in one answer.
const PAGE = 200;

/**
 * A long list read by pages, the API counting them all in X-Total-Count: a hole stands for an item not read yet,
 * load fills them. fetch reads one page, handing the query and onResponse to the API.
 */
export function usePages<T>(
  key: MaybeRefOrGetter<string>,
  fetch: (
    query: { limit: number; offset: number },
    onResponse: (context: { response: Response }) => void,
  ) => Promise<T[]>,
) {
  // The pages being read, so that a second load waits for the same read.
  const loading = new Map<string, Promise<void>>();

  async function read(page: number) {
    let total = 0;
    const items = await fetch(
      { limit: PAGE, offset: page * PAGE },
      ({ response }) => void (total = Number(response.headers.get('X-Total-Count'))),
    );
    return { page, items, total };
  }

  function place(all: (T | undefined)[], { page, items, total }: Awaited<ReturnType<typeof read>>) {
    all.length = total;
    all.splice(page * PAGE, items.length, ...items);
  }

  // Read again after every change: the first page and those read since, the total as it is now.
  const { data, status, error } = useLazyAsyncData(
    key,
    async () => {
      const pages = [0];
      for (let page = 1; page * PAGE < data.value.length; page++) if (data.value[page * PAGE]) pages.push(page);
      const all: (T | undefined)[] = [];
      for (const result of await Promise.all(pages.map(read))) place(all, result);
      return all;
    },
    { default: () => [] as (T | undefined)[] },
  );

  async function fill(current: string, page: number) {
    try {
      const result = await read(page);
      if (toValue(key) !== current) return; // Another list in the meantime, as a new search.
      const all = [...data.value];
      place(all, result);
      data.value = all;
    } catch {
      // The toast already told the user; scrolling there again tries again.
    }
  }

  /** Reads the pages holding the items from one index to another, both included, that are not read yet. */
  async function load(from: number, to: number) {
    const current = toValue(key);
    for (let page = Math.floor(from / PAGE); page <= Math.floor(to / PAGE); page++) {
      if (data.value[page * PAGE]) continue;
      const id = `${current}:${page}`;
      if (!loading.has(id))
        loading.set(
          id,
          fill(current, page).finally(() => loading.delete(id)),
        );
      await loading.get(id);
      if (toValue(key) !== current) return;
    }
  }

  return { items: data, status, error, load };
}

/** Items a folder holds by pages, the root without an id, in the order of useSort; kind keeps folders or notes only. */
export function useFolderPages(parentId?: string, kind?: MaybeRefOrGetter<Item['kind'] | undefined>) {
  const api = useApi();
  const sort = useSort();
  return usePages(
    () => `items:${parentId ?? 'root'}:${sort.value}:${toValue(kind) ?? ''}:pages`,
    (query, onResponse) =>
      api<Item[]>('/api/items', {
        query: { parent: parentId, sort: sort.value, kind: toValue(kind), ...query },
        onResponse,
      }),
  );
}
