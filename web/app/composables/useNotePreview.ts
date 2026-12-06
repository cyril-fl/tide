import type { components } from '~/types/api';

type ReadNote = components['schemas']['readnotes.Note'];

// The start of a note by id and version, read once; the tiles drawn in the same tick are read in one call.
const previews = new Map<string, Ref<string | undefined>>();
let batch: { id: string; key: string; text: Ref<string | undefined> }[] = [];
// What this tab holds of each note, saved or typed: its tiles follow the editor beside them (the list's preview unlocked)
// at each key, the list being read again only when tags, links or title change. A version newer in the list (an edit
// elsewhere) wins.
const mine = reactive(new Map<string, { version: string; text: string }>());

// TODO: cuts at 400 runes where the API cuts at a space and never in a <tag>, the tile clips the rest; share cut if a tile shows a broken tag.
const start = (text: string) => Array.from(text).slice(0, 400).join('');

/** Tells the tiles the note as this tab read or saved it. */
export function notePreviewSaved(id: string, version: string, text: string) {
  mine.set(id, { version, text: start(text) });
}

/** Tells the tiles the text typed in the editor, before it is saved. */
export function notePreviewTyped(id: string, text: string) {
  const held = mine.get(id);
  if (held) held.text = start(text);
}

async function flush(api: ReturnType<typeof useApi>) {
  const notes = batch;
  batch = [];
  for (let i = 0; i < notes.length; i += 50) {
    const chunk = notes.slice(i, i + 50);
    try {
      const read = await api<ReadNote[]>('/api/notes/read', {
        method: 'POST',
        body: { notes: chunk.map((note) => note.id), max_chars: 400 },
        quiet: true,
      });
      read.forEach((note, j) => (chunk[j]!.text.value = note.content ?? ''));
    } catch {
      // A note trashed meanwhile fails its batch: those tiles keep their icon, retried when drawn again.
      for (const note of chunk) previews.delete(note.key);
    }
  }
}

/** The start of a note's text, its title included as in Apple Notes, for its tile; undefined while read or when source gives none. */
export function useNotePreview(source: () => { id: string; version?: string } | undefined) {
  const api = useApi();
  return computed(() => {
    const note = source();
    if (!note) return undefined;
    const held = mine.get(note.id);
    if (held && Date.parse(held.version) >= Date.parse(note.version ?? '')) return held.text;
    const key = `${note.id}:${note.version ?? ''}`;
    let text = previews.get(key);
    if (!text) {
      text = ref<string>();
      previews.set(key, text);
      if (!batch.length) setTimeout(() => flush(api));
      batch.push({ id: note.id, key, text });
    }
    return text.value;
  });
}
