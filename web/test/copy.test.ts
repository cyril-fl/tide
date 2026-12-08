import { afterEach, expect, test } from 'bun:test';
import { copyText } from '../app/composables/useCopy';

const real = { navigator: globalThis.navigator, document: globalThis.document };
const set = (name: 'navigator' | 'document', value: unknown) =>
  Object.defineProperty(globalThis, name, { value, configurable: true, writable: true });
afterEach(() => {
  set('navigator', real.navigator);
  set('document', real.document);
});

/** A page without a secure context: no clipboard, and a copy command that fires its event or refuses. */
function plainHTTP(allowed: boolean) {
  const page = new EventTarget();
  const clipboard: Record<string, string> = {};
  set('navigator', {});
  set(
    'document',
    Object.assign(page, {
      execCommand() {
        if (!allowed) return false;
        const event = new Event('copy', { cancelable: true });
        Object.assign(event, { clipboardData: { setData: (type: string, text: string) => (clipboard[type] = text) } });
        page.dispatchEvent(event);
        return true;
      },
    }),
  );
  return clipboard;
}

test('copies through the clipboard when the browser has one', async () => {
  const written: string[] = [];
  set('navigator', { clipboard: { writeText: async (text: string) => void written.push(text) } });
  expect(await copyText('token')).toBe(true);
  expect(written).toEqual(['token']);
});

test('copies over plain HTTP through the copy event', async () => {
  const clipboard = plainHTTP(true);
  expect(await copyText('token')).toBe(true);
  expect(clipboard['text/plain']).toBe('token');
});

test('does not claim a copy the browser refused', async () => {
  plainHTTP(false);
  expect(await copyText('token')).toBe(false);
});
