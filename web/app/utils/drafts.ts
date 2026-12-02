import type { Changes } from './saver';

/** A note's text not sent yet (#265), with the version and the text it was typed over: the 409 merge reads both. */
export type Draft = Changes & { version?: string; base: string };

const PREFIX = 'draft:';

// localStorage may throw (private mode, full, blocked): the text then lives only as long as the page.
export function readDraft(noteId: string): Draft | null {
  try {
    return JSON.parse(localStorage.getItem(PREFIX + noteId) ?? 'null');
  } catch {
    return null;
  }
}

/** Keeps the draft, or forgets it when nothing waits to go. */
export function keepDraft(noteId: string, draft: Draft | null) {
  try {
    if (draft?.content !== undefined) localStorage.setItem(PREFIX + noteId, JSON.stringify(draft));
    else localStorage.removeItem(PREFIX + noteId);
  } catch {
    // Not kept: sent while the page lives.
  }
}

/** Forgets every draft: they are the account's. */
export function forgetDrafts() {
  try {
    Object.keys(localStorage)
      .filter((key) => key.startsWith(PREFIX))
      .forEach((key) => localStorage.removeItem(key));
  } catch {
    // Nothing to forget where nothing could be kept.
  }
}
