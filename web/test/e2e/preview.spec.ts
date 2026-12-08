import { expect, test } from '@playwright/test';
import { sandbox } from './helpers';

let box: Awaited<ReturnType<typeof sandbox>>;
test.beforeEach(async () => (box = await sandbox()));
test.afterEach(async () => box.dispose());

// The Ultra preview of the lists (#256): a click on a note shows it read only beside the folder, a [[link]] in it shows
// its note, ⌘-click still selects, a double click opens the note in the editor; the choice survives a
// reload, the search's list has it too, and on a phone it sits above the list, the line between dragged the right way.
test('the Ultra preview shows a note read only beside its list', async ({ page }) => {
  const other = await box.note(`# Other ${box.prefix}\n\nAilleurs`);
  const first = await box.note(
    `# First ${box.prefix}\n\nPremier texte [Other ${box.prefix}](note:${other.id})\n\n- [x] Tâche faite`,
  );
  const preview = page.getByRole('region', { name: 'Aperçu' });
  const row = (title: string) => page.locator('[data-id]').getByRole('link', { name: `${title} ${box.prefix}` });
  try {
    await box.api.patch('/api/me', { data: { plan: 'ultra' } });
    await page.goto(`/folders/${box.folder.id}`);
    await page.getByRole('button', { name: 'Aperçu' }).click();
    await expect(preview.getByText('Cliquez sur une note pour la lire ici')).toBeVisible();

    await row('First').click();
    await expect(preview.getByRole('heading', { name: `First ${box.prefix}` })).toBeVisible();
    await expect(preview.getByText('Premier texte')).toBeVisible();
    // A task list is read too, its box checked.
    await expect(preview.getByText('Tâche faite', { exact: true })).toBeVisible();
    await expect(preview.getByRole('checkbox')).toBeChecked();
    await expect(page).toHaveURL(`/folders/${box.folder.id}`);
    await expect(preview.locator('[contenteditable="true"]')).toHaveCount(0);

    await preview.locator('a[data-wikilink]').click();
    await expect(preview.getByText('Ailleurs')).toBeVisible();

    // ⌘-click selects, the preview stays; a plain click then checks; ⇧-click starts from the note shown.
    await row('First').click({ modifiers: ['ControlOrMeta'] });
    await expect(page.getByText('1 sélectionné')).toBeVisible();
    await expect(preview.getByText('Ailleurs')).toBeVisible();
    await row('Other').click();
    await expect(page.getByText('2 sélectionnés')).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(page.getByText(/sélectionné/)).toHaveCount(0);
    await row('First').click({ modifiers: ['Shift'] });
    await expect(page.getByText('2 sélectionnés')).toBeVisible();
    await page.keyboard.press('Escape');

    await page.locator(`[data-id="${other.id}"] a`).dblclick();
    await expect(page).toHaveURL(`/notes/${other.id}`);
    await expect(page.getByRole('textbox').getByText('Ailleurs')).toBeVisible();

    // Kept across a reload; a double click opens the note.
    await page.goto(`/folders/${box.folder.id}`);
    await expect(page.getByRole('button', { name: 'Aperçu' })).toHaveAttribute('aria-pressed', 'true');
    await row('First').dblclick();
    await expect(page).toHaveURL(`/notes/${first.id}`);

    await page.goto(`/search?q=${box.prefix}`);
    await page.locator(`[data-id="${other.id}"] a`).click();
    await expect(preview.getByText('Ailleurs')).toBeVisible();

    // A phone: the preview sits above the list once a note is shown, its button opens the note.
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto(`/folders/${box.folder.id}`);
    await expect(preview).toHaveCount(0);
    await row('First').click();
    await expect(preview.getByText('Premier texte')).toBeVisible();
    await expect(page).toHaveURL(`/folders/${box.folder.id}`);
    const above = (await preview.boundingBox())!.y < (await row('First').boundingBox())!.y;
    expect(above).toBe(true);
    // Dragged up, the line shrinks the preview above it (reka-ui once took the panels in their mount order: backwards).
    const tall = (await preview.boundingBox())!.height;
    const line = (await page.locator('[role="separator"][aria-controls="preview"]').boundingBox())!;
    await page.mouse.move(line.x + line.width / 2, line.y + line.height / 2);
    await page.mouse.down();
    await page.mouse.move(line.x + line.width / 2, line.y - 100, { steps: 5 });
    await page.mouse.up();
    await expect.poll(async () => (await preview.boundingBox())!.height).toBeLessThan(tall);
    await preview.getByRole('link', { name: 'Ouvrir la note' }).click();
    await expect(page).toHaveURL(`/notes/${first.id}`);
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

// Typed in the preview unlocked, the text shows in the note's tile beside it as typed, before it is saved.
test("the preview's edits show in the note's tile", async ({ page }) => {
  const note = await box.note(`# Tile ${box.prefix}\n\nAvant`);
  const preview = page.getByRole('region', { name: 'Aperçu' });
  const tile = page.locator(`[data-id="${note.id}"]`);
  const before = await (await box.api.get('/api/me')).json();
  try {
    await box.api.patch('/api/me', { data: { plan: 'ultra', view: 'grid', note_previews: true } });
    await page.goto(`/folders/${box.folder.id}`);
    const toggle = page.getByRole('button', { name: 'Aperçu' });
    if ((await toggle.getAttribute('aria-pressed')) !== 'true') await toggle.click();
    await expect(tile).toContainText('Avant');

    await tile.getByRole('link').click();
    await preview.getByRole('button', { name: 'Modifier ici' }).click();
    await preview.locator('[contenteditable="true"]').getByText('Avant').click();
    // The save is held until the tile shows the text: it cannot be what drew it.
    let release!: () => void;
    const held = new Promise<void>((resolve) => (release = resolve));
    await page.route(`**/api/notes/${note.id}`, async (route) => {
      if (route.request().method() === 'PATCH') await held;
      await route.continue();
    });
    const saved = page.waitForResponse(
      (r) => r.url().endsWith(`/api/notes/${note.id}`) && r.request().method() === 'PATCH',
    );
    await page.keyboard.press('End');
    await page.keyboard.type(' Après');
    await expect(tile).toContainText('Avant Après');
    release();
    await saved;
    await expect(tile).toContainText('Avant Après');
  } finally {
    await box.api.patch('/api/me', { data: { plan: before.plan, view: before.view, note_previews: true } });
  }
});

// A note's tile shows its image shrunk by the API (#271), loaded lazily; a PDF cited as an image leaves the tile.
test("a note's tile shows its image at the tile's width", async ({ page }) => {
  await page.goto('/');
  const png = await page.evaluate(() => {
    const canvas = Object.assign(document.createElement('canvas'), { width: 600, height: 300 });
    const ctx = canvas.getContext('2d')!;
    ctx.fillStyle = '#c33';
    ctx.fillRect(0, 0, 600, 300);
    return canvas.toDataURL('image/png').split(',')[1]!;
  });
  const upload = async (name: string, data: Buffer, type: string) => {
    const response = await box.api.post(`/api/files?name=${name}`, { data, headers: { 'Content-Type': type } });
    return `/api/files/${((await response.json()) as { id: string }).id}`;
  };
  const image = await upload('photo.png', Buffer.from(png, 'base64'), 'image/png');
  const pdf = await upload('menu.pdf', Buffer.from('%PDF-1.7 ...'), 'application/pdf');
  const note = await box.note(`# Photo ${box.prefix}\n\n![photo](${image})\n\n![menu](${pdf})\n\nTexte`);
  const tile = page.locator(`[data-id="${note.id}"] .tile-text`);
  const before = await (await box.api.get('/api/me')).json();
  try {
    await box.api.patch('/api/me', { data: { plan: 'ultra', view: 'grid', note_previews: true } });
    await page.goto(`/folders/${box.folder.id}`);
    await expect(tile).toContainText('Texte');
    const img = tile.locator('img');
    await expect(img).toHaveCount(1);
    await expect(img).toHaveAttribute('src', new RegExp(`${image}\\?w=256$`));
    await expect(img).toHaveAttribute('loading', 'lazy');
    await expect.poll(() => img.evaluate((el: HTMLImageElement) => el.naturalWidth)).toBe(256);
  } finally {
    await box.api.patch('/api/me', { data: { plan: before.plan, view: before.view, note_previews: true } });
  }
});

// Unlocked, the preview writes in place (the grid stays offered beside it); locked again or at the next note, it
// reads; a note locked has no padlock to open.
test('the Ultra preview unlocks a note to edit it in place', async ({ page }) => {
  const note = await box.note(`# Quick ${box.prefix}\n\nAvant`);
  const locked = await box.note(`# Locked ${box.prefix}\n\nFigé`);
  await box.api.patch(`/api/notes/${locked.id}`, { data: { readonly: true } });
  const preview = page.getByRole('region', { name: 'Aperçu' });
  const row = (title: string) => page.locator('[data-id]').getByRole('link', { name: `${title} ${box.prefix}` });
  try {
    await box.api.patch('/api/me', { data: { plan: 'ultra' } });
    await page.goto(`/folders/${box.folder.id}`);
    const toggle = page.getByRole('button', { name: 'Aperçu' });
    if ((await toggle.getAttribute('aria-pressed')) !== 'true') await toggle.click();
    await expect(page.getByRole('button', { name: /Vue (mosaïque|liste)/ })).toBeVisible();

    await row('Quick').click();
    await expect(preview.locator('[contenteditable="true"]')).toHaveCount(0);
    await preview.getByRole('button', { name: 'Modifier ici' }).click();
    const editor = preview.locator('[contenteditable="true"]');
    await editor.getByText('Avant').click();
    const saved = page.waitForResponse(
      (r) => r.url().endsWith(`/api/notes/${note.id}`) && r.request().method() === 'PATCH',
    );
    await page.keyboard.press('End');
    await page.keyboard.type(' Après');
    await saved;
    // Locked from the editor in place: the padlock shows in the preview's header and on the list's row, no reload;
    // unlocked again, the preview offers to read.
    const lock = preview.getByRole('button', { name: 'Verrouiller en lecture seule' });
    await lock.click();
    await expect(preview.locator('header').getByLabel('Verrouillée')).toBeVisible();
    await expect(page.locator(`[data-id="${note.id}"]`).getByLabel('Verrouillée')).toBeVisible();
    await lock.click();
    await expect(page.locator(`[data-id="${note.id}"]`).getByLabel('Verrouillée')).toHaveCount(0);
    await preview.getByRole('button', { name: 'Revenir à la lecture' }).click();
    await expect(preview.locator('[contenteditable="true"]')).toHaveCount(0);
    await expect(preview.getByText('Avant Après')).toBeVisible();

    await row('Locked').click();
    await expect(preview.getByText('Figé')).toBeVisible();
    await expect(preview.getByRole('button', { name: 'Modifier ici' })).toHaveCount(0);
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

// A text replaced in every note from the palette (Ultra): the note shown in the preview reads the new text.
test('the preview follows a text replaced in every note', async ({ page }) => {
  const word = `${box.prefix}word`;
  await box.note(`# Shown ${box.prefix}\n\na ${word}`);
  const preview = page.getByRole('region', { name: 'Aperçu' });
  try {
    await box.api.patch('/api/me', { data: { plan: 'ultra' } });
    await page.goto(`/folders/${box.folder.id}`);
    const toggle = page.getByRole('button', { name: 'Aperçu' });
    if ((await toggle.getAttribute('aria-pressed')) !== 'true') await toggle.click();
    await page
      .locator('[data-id]')
      .getByRole('link', { name: `Shown ${box.prefix}` })
      .click();
    await expect(preview.getByText(`a ${word}`)).toBeVisible();

    await page.keyboard.press('ControlOrMeta+k');
    await page.getByRole('option', { name: 'Remplacer dans toutes les notes' }).click();
    const dialog = page.getByRole('dialog');
    await dialog.getByRole('textbox', { name: 'Texte à remplacer' }).fill(word);
    await dialog.getByRole('textbox', { name: 'Remplacer par' }).fill('done');
    await dialog.getByRole('button', { name: 'Remplacer cette occurrence' }).first().click();
    await expect(dialog).toContainText('Aucune note modifiable');
    await page.keyboard.press('Escape'); // The dialog hides the page from the accessibility tree.
    await expect(preview.getByText('a done')).toBeVisible();
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

// The line between the list and the preview resizes the list; a double click puts back its default width.
test('the list beside the preview resizes', async ({ page }) => {
  await box.note(`# Large ${box.prefix}`);
  const handle = page.getByRole('main').getByRole('separator');
  const width = async () => (await page.locator('[data-slot="body"]').last().boundingBox())!.width;
  try {
    await box.api.patch('/api/me', { data: { plan: 'ultra' } });
    await page.goto(`/folders/${box.folder.id}`);
    await page.getByRole('button', { name: 'Aperçu' }).click();
    await expect(handle).toBeVisible();
    const before = await width();
    const handleBox = (await handle.boundingBox())!;
    await page.mouse.move(handleBox.x + handleBox.width / 2, handleBox.y + 50);
    await page.mouse.down();
    await page.mouse.move(handleBox.x + 120, handleBox.y + 50, { steps: 5 });
    await page.mouse.up();
    await expect.poll(width).toBeGreaterThan(before + 100);

    await handle.dblclick();
    await expect.poll(width).toBeCloseTo(before, 0);
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
    await page.evaluate(() => localStorage.removeItem('list-preview-sizes'));
  }
});
