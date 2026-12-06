import { expect, test } from '@playwright/test';
import { cursorAtEnd, sandbox } from './helpers';

let box: Awaited<ReturnType<typeof sandbox>>;
test.beforeEach(async () => (box = await sandbox()));
test.afterEach(async () => box.dispose());

test('a pasted PDF is sent to the API, cited as a link, and downloads under its name', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} pdf\n\ntexte`);
  await page.goto(`/notes/${note.id}`);
  const editor = page.locator('.ProseMirror');
  await cursorAtEnd(editor);
  await editor.evaluate((element) => {
    const data = new DataTransfer();
    data.items.add(new File(['%PDF-1.7 ...'], 'rapport.pdf', { type: 'application/pdf' }));
    element.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }));
  });

  await expect
    .poll(() => box.content(note.id), { timeout: 5000 })
    .toMatch(/\[rapport\.pdf\]\(\/api\/files\/[0-9a-f-]{36}\)/);

  // Read back from the markdown, the link still downloads.
  await page.reload();
  const download = page.waitForEvent('download');
  await page.locator('.ProseMirror a', { hasText: 'rapport.pdf' }).click();
  expect((await download).suggestedFilename()).toBe('rapport.pdf');
  await expect(page).toHaveURL(`/notes/${note.id}`);
});

// A 1x1 PNG: the API reads the bytes, not the name.
const PNG = 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==';

test('the import button of the toolbar sends the picked image and writes it in the note', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} import\n\ntexte`);
  await page.goto(`/notes/${note.id}`);
  await cursorAtEnd(page.locator('.ProseMirror'));

  const chooser = page.waitForEvent('filechooser');
  await page.getByRole('button', { name: 'Importer une image ou un fichier' }).click();
  await (await chooser).setFiles({ name: 'photo.png', mimeType: 'image/png', buffer: Buffer.from(PNG, 'base64') });

  await expect
    .poll(() => box.content(note.id), { timeout: 5000 })
    .toMatch(/!\[photo\.png\]\(\/api\/files\/[0-9a-f-]{36}\)/);

  // Read back from the markdown, the image is shown from the API.
  await page.reload();
  await expect(page.locator('.ProseMirror img')).toHaveAttribute('src', /\/api\/files\/[0-9a-f-]{36}$/);
});

test('a file being sent shows in a toast whose Cancel stops it, nothing written in the note', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} annulé\n\ntexte`);
  // The API never answers: the upload stays in progress until it is canceled.
  await page.route('**/api/files?*', () => {});
  await page.goto(`/notes/${note.id}`);
  await cursorAtEnd(page.locator('.ProseMirror'));

  const chooser = page.waitForEvent('filechooser');
  await page.getByRole('button', { name: 'Importer une image ou un fichier' }).click();
  await (await chooser).setFiles({ name: 'lent.png', mimeType: 'image/png', buffer: Buffer.from(PNG, 'base64') });

  const toast = page.getByRole('region').locator('li', { hasText: 'Envoi de lent.png' });
  await expect(toast).toBeVisible();
  await toast.getByRole('button', { name: 'Annuler' }).click();
  await expect(toast).toBeHidden();
  await expect(page.locator('.ProseMirror img')).toHaveCount(0);
});

test('a link to a file the API no longer has leaves the note open', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} cassé\n\n[absent.pdf](/api/files/3f2a0000-0000-0000-0000-00000000abcd)`);
  await page.goto(`/notes/${note.id}`);

  // The 404 of the API is JSON: it goes to the thrown-away tab, not over the editor.
  const popup = page.waitForEvent('popup');
  await page.locator('.ProseMirror a', { hasText: 'absent.pdf' }).click();
  await (await popup).close();
  await expect(page).toHaveURL(`/notes/${note.id}`);
  await expect(page.locator('.ProseMirror')).toContainText('absent.pdf');
});

test('a PDF cited as an image that the browser cannot draw shows as the link to the file', async ({ page }) => {
  const upload = await box.api.post('/api/files?name=menu.pdf', {
    data: Buffer.from('%PDF-1.7 ...'),
    headers: { 'Content-Type': 'application/pdf' },
  });
  const src = `/api/files/${((await upload.json()) as { id: string }).id}`;
  const note = await box.note(`# ${box.prefix} pdf image\n\n![menu.pdf](${src} "medium")`);
  await page.goto(`/notes/${note.id}`);

  // Chrome does not draw a PDF in an img, unlike Safari: the broken image gives way to the link.
  const link = page.locator('.ProseMirror a', { hasText: 'menu.pdf' });
  await expect(link).toBeVisible();
  await expect(page.locator('.ProseMirror img')).toHaveCount(0);
  const download = page.waitForEvent('download');
  await link.click();
  expect((await download).suggestedFilename()).toBe('menu.pdf');
  await expect(page).toHaveURL(`/notes/${note.id}`);
  // Only the rendering falls back: the note keeps its image form, the preview of Safari.
  expect(await box.content(note.id)).toContain(`![menu.pdf](${src} "medium")`);
});
