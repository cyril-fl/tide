// restore: the content is a version restored, the API keeps the text it replaces in the history.
export type Changes = { content?: string; restore?: true };

// send returns false when the changes cannot go yet: they wait for the next ones.
export type Send = (changes: Changes) => Promise<boolean | undefined>;

/** Sends one request at a time and merges what comes meanwhile: two quick edits of a new note must not create two notes.
 * unsent hears what is not sent yet (null once all went), to keep it beyond a reload (#265); take leaves it as heard. */
export function createSaver(send: Send, delay = 1500, unsent?: (changes: Changes | null) => void) {
  let pending: Changes | null = null;
  let sending: Changes | null = null;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let running: Promise<void> | null = null;

  const report = () => unsent?.(pending || sending ? { ...sending, ...pending } : null);

  function keep(changes: Changes) {
    pending = { ...changes, ...pending };
  }

  async function drain() {
    while (pending) {
      const changes: Changes = pending;
      pending = null;
      sending = changes;
      try {
        if ((await send(changes)) === false) return keep(changes);
      } catch {
        return keep(changes); // Sent again with the next edit, or when leaving the page.
      } finally {
        sending = null;
      }
      report();
    }
  }

  function flush(): Promise<void> {
    clearTimeout(timer);
    running ??= drain().finally(() => {
      running = null;
    });
    return running;
  }

  function push(changes: Changes) {
    pending = { ...pending, ...changes };
    report();
    clearTimeout(timer);
    timer = setTimeout(flush, delay);
  }

  /** Empties the queue and gives what was in it. */
  function take(): Changes | null {
    const changes = pending;
    pending = null;
    clearTimeout(timer);
    return changes;
  }

  return { push, flush, take, isBusy: () => running !== null, isIdle: () => !pending && !running };
}
