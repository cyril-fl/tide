import type { Item, ItemDetail } from '~/types/items';
import type { Changes } from '~/utils/saver';

/** The note editor's state leaving the note reads and writes. */
type LeftNote = {
  id: Ref<string | undefined>;
  parent: Ref<string | undefined>;
  isEmpty: Ref<boolean>;
  failed: Ref<boolean>;
  /** The panel of the editor holding the note (#253). */
  panelId?: string;
  saver: ReturnType<typeof createSaver>;
  /** The version the text is written over (#62). */
  version: () => string | undefined;
  remember: (note: ItemDetail) => void;
  /** A new note created by the save. */
  created: (id: string) => void;
};

/** What is typed in a note goes when the note is left, its page closes or hides (requests that outlive the page, keepalive), or the network comes back. */
export function useLeaveNote(note: LeftNote) {
  const { id, parent, isEmpty, failed, saver, panelId, version, remember, created } = note;
  const api = useApi();
  const { t } = useI18n();
  const { confirm } = useDialogs();
  const { removeItem } = useItems();
  const tabs = useTabs();
  const baseURL = useRuntimeConfig().public.apiBase;

  function closeBody(changes: Changes) {
    return JSON.stringify(id.value ? { ...changes, updated_at: version() } : { ...changes, parent_id: parent.value });
  }
  // A keepalive body is limited to 64 KiB (beacon too): beyond it the browser refuses the request.
  const fitsKeepalive = (body: string) => new Blob([body]).size <= 64 * 1024;

  function saveOnClose() {
    if (id.value && isEmpty.value) {
      saver.take();
      fetch(`${baseURL}/api/notes/${id.value}`, { method: 'DELETE', keepalive: true, credentials: 'include' });
      return;
    }
    if (saver.isBusy() && !id.value) return; // The note is being created: a second POST would duplicate it.
    const changes = saver.take();
    if (!changes || (!id.value && !changes.content)) return;

    const body = closeBody(changes);
    if (!fitsKeepalive(body)) {
      saver.push(changes);
      return void saver.flush(); // A plain request: the page hidden lives on, a closing tab was held by holdLongNote.
    }
    const url = `${baseURL}/api/notes${id.value ? `/${id.value}` : ''}`;
    // Refused or not sent, the changes go back in the queue: a page that lives on sends them again, its errors shown (#90).
    return fetch(url, {
      method: id.value ? 'PATCH' : 'POST',
      body,
      keepalive: true,
      credentials: 'include',
      headers: { 'Content-Type': 'application/json' },
    }).then(
      (response) => {
        if (!response.ok) saver.push(changes);
        return response;
      },
      () => void saver.push(changes),
    );
  }
  useEventListener(window, 'pagehide', saveOnClose);

  // A closing tab cancels a plain request: for a note too long for keepalive, the browser asks to wait while it goes.
  // TODO: iOS has no beforeunload, a note over 64 KiB closed from the app switcher within 1.5 s of typing loses those words; fix with a diff PATCH if it happens.
  function holdLongNote(event: BeforeUnloadEvent) {
    const changes = saver.take();
    if (!changes) return;
    saver.push(changes);
    if (fitsKeepalive(closeBody(changes))) return;
    event.preventDefault();
    void saver.flush();
  }
  useEventListener(window, 'beforeunload', holdLongNote);

  // iOS sends no pagehide on a lock or an app switch, and freezes the 1.5 s timer (#65). The page lives on:
  // the answer gives the editor its new version, or the next PATCH would be stale. An emptied note is not trashed on a mere switch.
  async function saveOnHide() {
    if (document.visibilityState !== 'hidden' || isEmpty.value || saver.isBusy()) return;
    const response = await saveOnClose();
    if (!response?.ok) return;
    if (id.value) return remember(await response.json());
    const item: Item = await response.json();
    created(item.id);
    remember(await api<ItemDetail>(`/api/notes/${item.id}`));
  }
  useEventListener(document, 'visibilitychange', saveOnHide);

  // A failed save waits in the queue: one stops typing after a cut, so the network or the page coming back sends it (#259).
  useEventListener(window, 'online', () => void saver.flush());
  useEventListener(document, 'visibilitychange', () => {
    if (document.visibilityState === 'visible') void saver.flush();
  });

  // Leaving the note: what is typed goes first, a save failed asks before it is lost.
  async function leave() {
    if (isEmpty.value) {
      saver.take();
      return true;
    }
    await saver.flush();
    if (!failed.value) return true;
    const confirmed = await confirm({
      title: t('note.unsaved'),
      description: t('note.unsavedDescription'),
      action: t('note.leaveAnyway'),
    });
    return confirmed === true;
  }
  // Leaving the note page. Within it, the panels call leave before another note replaces this one (useTabs), as the editor
  // is replaced by key: an edit unsent would be lost with it.
  onBeforeRouteLeave(leave);
  if (panelId) tabs.leaves.set(panelId, leave);
  onBeforeUnmount(() => panelId && tabs.leaves.get(panelId) === leave && tabs.leaves.delete(panelId));

  // A note left empty goes to the trash, with its last saved content. Not while typing: clearing it to rewrite it must not close it.
  onBeforeUnmount(async () => {
    if (!id.value || !isEmpty.value) return;
    await saver.flush(); // A save in progress would fail on a removed note.
    await removeItem({ id: id.value, kind: 'note' });
  });
}
