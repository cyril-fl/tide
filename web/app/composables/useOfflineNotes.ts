/** The choices of how many recent notes this device keeps for offline (#264), 0 none. */
export const offlineNoteChoices = [0, 50, 100, 200];

/** Per device, not on the account: the service worker's cache lives on the device, a phone has less room than a tablet. */
export const useOfflineNotes = createGlobalState(() => useLocalStorage('offline-notes', 100));
