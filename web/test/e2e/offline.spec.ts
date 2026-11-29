import { expect, test } from '@playwright/test';
import { API, APP } from '../../playwright.config';
import { sandbox } from './helpers';

// The service worker comes with the generated app the API serves (tide-server serve --web), not with nuxt dev.
test.skip(APP !== API, 'needs the generated app served by the API: E2E_APP and E2E_API on the same origin');
test.use({ serviceWorkers: 'allow' });

let box: Awaited<ReturnType<typeof sandbox>>;
test.beforeEach(async () => (box = await sandbox()));
test.afterEach(async () => box.dispose());

const PNG = 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==';

test('offline, the app opens from the service worker with the images seen, and the API is never served stale', async ({
  page,
  context,
}) => {
  const upload = await box.api.post('/api/files?name=photo.png', {
    data: Buffer.from(PNG, 'base64'),
    headers: { 'Content-Type': 'image/png' },
  });
  const src = `/api/files/${((await upload.json()) as { id: string }).id}`;
  const note = await box.note(`# ${box.prefix} photo\n\n![photo.png](${src})`);

  await page.goto(`/notes/${note.id}`);
  // The first visit installs the service worker; the image goes through it from the next load on.
  await page.waitForFunction(() => navigator.serviceWorker.controller);
  await page.reload();
  const image = page.locator('.ProseMirror img');
  await expect(image).toHaveAttribute('src', src);
  await expect.poll(() => image.evaluate((img: HTMLImageElement) => img.complete && img.naturalWidth)).toBe(1);

  await context.setOffline(true);
  await page.reload();
  await expect(page.getByRole('status').filter({ hasText: 'Hors ligne' })).toBeVisible();
  const status = (url: string) =>
    page.evaluate(
      (url) =>
        fetch(url).then(
          (response) => response.status,
          () => 'failed',
        ),
      url,
    );
  expect(await status(src)).toBe(200);
  expect(await status('/api/files/3f2a0000-0000-0000-0000-00000000abcd')).toBe('failed');
  expect(await status(`/api/notes/${note.id}`)).toBe('failed');
});
