import { expect, test, type Locator, type Page, type Route } from '@playwright/test';
import { cursorAtEnd, sandbox, sourceText } from './helpers';

let box: Awaited<ReturnType<typeof sandbox>>;
test.beforeEach(async () => (box = await sandbox()));
test.afterEach(async () => box.dispose());

test('the palette finds a note and opens it', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} palette\n\ntexte`);
  await page.goto('/');
  await expect(page.getByRole('button', { name: /Rechercher/ })).toBeVisible();
  await page.keyboard.press('ControlOrMeta+k');
  await page.getByPlaceholder('Chercher une note, une action…').fill(`${box.prefix} palette`);
  await page.getByRole('option', { name: new RegExp(`^${box.prefix} palette`) }).click();
  await expect(page).toHaveURL(`/notes/${note.id}`);
});

// The theme action is a Pro one: the account goes Pro for the test, then back.
test('a theme highlighted in the palette shows on the app, Escape puts the account one back unsaved', async ({
  page,
}) => {
  const primary = () =>
    page.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--ui-primary').trim());
  try {
    await box.api.patch('/api/me', { data: { plan: 'pro' } });
    await page.goto('/');
    await expect(page.getByRole('button', { name: /Rechercher/ })).toBeVisible();
    const before = await primary();
    await page.keyboard.press('ControlOrMeta+k');
    // The notes found redraw the list: the click waits for them.
    const searched = page.waitForResponse((response) => response.url().includes('/api/search'));
    await page.getByPlaceholder('Chercher une note, une action…').fill('thème');
    await searched;
    await page.getByRole('option', { name: 'Changer de thème', exact: true }).click();
    const options = page.getByRole('option');
    await expect(options).toHaveCount(8);
    // The list opens on the account's theme, the app unchanged; another one hovered shows at once.
    const current = page.locator('[role=option][data-highlighted]');
    await expect(current).toHaveCount(1);
    expect(await primary()).toBe(before);
    const other = options.filter({ hasNotText: (await current.textContent())! }).first();
    await other.hover();
    await expect.poll(primary).not.toBe(before);
    await page.keyboard.press('Escape');
    await expect(page.getByRole('dialog')).toBeHidden();
    await expect.poll(primary).toBe(before);
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

test('a note found in the palette has the menu of its right-click: its … button, a right-click or →', async ({
  page,
}) => {
  const shelf = await (
    await box.api.post('/api/folders', { data: { title: 'Rangée', parent_id: box.folder.id } })
  ).json();
  const note = await box.note(`# ${box.prefix} menu`);
  const parent = async () => (await (await box.api.get(`/api/notes/${note.id}`)).json()).item.parent_id;
  await page.goto('/');
  await expect(page.getByRole('button', { name: /Rechercher/ })).toBeVisible();
  const search = page.getByPlaceholder('Chercher une note, une action…');
  const row = page.getByRole('option', { name: new RegExp(`^${box.prefix} menu`) });

  await page.keyboard.press('ControlOrMeta+k');
  await search.fill(`${box.prefix} menu`);
  await row.hover();
  await row.getByRole('button', { name: 'Actions' }).click();
  await expect(page.getByRole('menuitem', { name: 'Exporter' })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.getByRole('menuitem', { name: 'Exporter' })).toBeHidden();
  await expect(search).toBeFocused(); // The menu closed gives the keys back to the search.

  await row.click({ button: 'right' });
  await expect(page.getByRole('menuitem', { name: 'Exporter' })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(search).toBeFocused();
  await expect(row).toHaveAttribute('data-highlighted'); // Still on its note: → opens its menu again.
  await page.keyboard.press('ArrowRight');
  await expect(page.getByRole('menuitem', { name: 'Exporter' })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(search).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(search).toBeHidden();

  // Typed, the first note found is highlighted: → opens its menu.
  await page.keyboard.press('ControlOrMeta+k');
  await search.fill(`${box.prefix} menu`);
  await expect(row).toHaveAttribute('data-highlighted');
  await page.keyboard.press('ArrowRight');
  await page.getByRole('menuitem', { name: 'Déplacer vers…' }).click();
  await page.getByPlaceholder('Déplacer vers…').fill('Rangée');
  await page.getByRole('option', { name: 'Rangée' }).filter({ hasText: box.prefix }).click();
  await expect.poll(parent).toBe(shelf.id);
  await expect(page.getByRole('dialog')).toBeHidden();
  await page.keyboard.press('ControlOrMeta+z'); // The palette read where the note was.
  await expect.poll(parent).toBe(box.folder.id);
});

test('[[ offers the notes and links by id', async ({ page }) => {
  const target = await box.note(`# ${box.prefix} cible`);
  const source = await box.note(`# ${box.prefix} source\n\nVoir`);
  await page.goto(`/notes/${source.id}`);
  const editor = page.locator('.ProseMirror');
  await cursorAtEnd(editor);
  await page.keyboard.type(' [[cible');
  await page.getByRole('option', { name: new RegExp(`${box.prefix} cible`) }).click();
  await expect(editor.locator(`a[data-note="${target.id}"]`)).toBeVisible();

  await expect.poll(() => box.content(source.id), { timeout: 5000 }).toContain(`](note:${target.id})`);
  await editor.locator(`a[data-note="${target.id}"]`).click();
  await expect(page).toHaveURL(`/notes/${target.id}`);
});

// A fork keeps its original's title: [[ offers it by its number, and [[Title@n]] typed by hand reaches it too.
test('[[ offers a fork by its number and a typed [[Title@n]] reaches it', async ({ page }) => {
  const original = await box.note(`# ${box.prefix} tarte`);
  const response = await box.api.post(`/api/notes/${original.id}/forks`, {
    data: { content: `# ${box.prefix} tarte` },
  });
  const fork = (await response.json()) as { id: string };
  const typed = await box.note(`# ${box.prefix} typed\n\n[[${box.prefix} tarte@1]]`);
  await expect.poll(() => box.content(typed.id)).toContain(`[${box.prefix} tarte@1](note:${fork.id})`);

  const source = await box.note(`# ${box.prefix} source\n\nVoir`);
  await page.goto(`/notes/${source.id}`);
  const editor = page.locator('.ProseMirror');
  await cursorAtEnd(editor);
  await page.keyboard.type(' [[tarte@1');
  await page.getByRole('option', { name: new RegExp(`${box.prefix} tarte@1`) }).click();
  await expect(editor.locator(`a[data-note="${fork.id}"]`)).toHaveText(`${box.prefix} tarte@1`);
  await expect.poll(() => box.content(source.id), { timeout: 5000 }).toContain(`](note:${fork.id})`);
});

// A tag deleted from the sidebar is erased from the text of its notes: the note open beside shows it gone, and typing then
// does not write it back.
test('a tag deleted from the sidebar leaves the open note', async ({ page }) => {
  const tag = `${box.prefix}-gone`;
  const note = await box.note(`# ${box.prefix} tagged\n\nTexte #${tag}`);
  await page.goto(`/notes/${note.id}`);
  const editor = page.locator('.ProseMirror');
  await expect(editor).toContainText(`#${tag}`);

  await page
    .getByRole('navigation')
    .getByRole('link', { name: `#${tag}`, exact: true })
    .click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Supprimer' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Supprimer' }).click();
  await expect(editor).not.toContainText(`#${tag}`);

  await cursorAtEnd(editor);
  await page.keyboard.type(' suite');
  await expect.poll(() => box.content(note.id), { timeout: 5000 }).toContain('suite');
  expect(await box.content(note.id)).not.toContain(`#${tag}`);
});

test('# offers the existing tags', async ({ page }) => {
  await box.note(`# ${box.prefix} tagged\n\n#${box.prefix}-tag`);
  const source = await box.note(`# ${box.prefix} source\n\nVoir`);
  await page.goto(`/notes/${source.id}`);
  const editor = page.locator('.ProseMirror');
  await cursorAtEnd(editor);
  await page.keyboard.type(` #${box.prefix}-t`);
  await page.getByRole('option', { name: `${box.prefix}-tag` }).click();

  await expect.poll(() => box.content(source.id), { timeout: 5000 }).toContain(`#${box.prefix}-tag`);
});

test('a [[link]] typed by hand waits, then the API points it to its note', async ({ page }) => {
  const target = await box.note(`# ${box.prefix} main`);
  const source = await box.note(`# ${box.prefix} tapé\n\nVoir`);
  await page.goto(`/notes/${source.id}`);
  const editor = page.locator('.ProseMirror');
  await cursorAtEnd(editor);
  await page.keyboard.type(` [[${box.prefix} main]]`);
  await page.keyboard.press('Escape');
  await expect(editor.locator('a.wikilink-waiting')).toBeVisible();
  await expect.poll(() => box.content(source.id), { timeout: 5000 }).toContain(`](note:${target.id})`);
});

test('a comment typed in the editor vanishes from sight and stays in the markdown', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} commentaire\n\n<!-- déjà là -->\n\nVoir`);
  await page.goto(`/notes/${note.id}`);
  const editor = page.locator('.ProseMirror');
  await expect(editor).not.toContainText('déjà là');
  await cursorAtEnd(editor);
  await page.keyboard.type(' a %%caché%% b');
  await expect(editor).toContainText('a  b');
  await expect(editor).not.toContainText('caché');
  await expect
    .poll(() => box.content(note.id), { timeout: 5000 })
    .toBe(`# ${box.prefix} commentaire\n\n<!-- déjà là -->\n\nVoir a %%caché%% b`);
});

test('a [[link]] several notes answer looks ambiguous, a link to none only waits', async ({ page }) => {
  await box.note(`# ${box.prefix} twin`);
  await box.note(`# ${box.prefix} twin`);
  const source = await box.note(`# ${box.prefix} ambigu\n\n[[${box.prefix} twin]] [[${box.prefix} nowhere]]`);
  await page.goto(`/notes/${source.id}`);
  const editor = page.locator('.ProseMirror');
  await expect(editor.locator('a.wikilink-ambiguous')).toHaveText(`${box.prefix} twin`);
  await expect(editor.locator('a.wikilink-waiting:not(.wikilink-ambiguous)')).toHaveText(`${box.prefix} nowhere`);
});

test('a web link turns into a large card, then a mini one, kept in the markdown', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} carte\n\nVoir [Exemple](https://example.com) ici`);
  await page.goto(`/notes/${note.id}`);
  const editor = page.locator('.ProseMirror');
  await editor.getByText('Exemple').click({ button: 'right' });
  await page.getByRole('button', { name: 'Large' }).click();
  await expect(editor.locator('a.link-card-large')).toContainText('Exemple');
  await expect.poll(() => box.content(note.id), { timeout: 5000 }).toContain('[Exemple](https://example.com "large")');

  await editor.locator('a.link-card').click({ button: 'right' });
  await page.getByRole('button', { name: 'Mini' }).click();
  await expect.poll(() => box.content(note.id), { timeout: 5000 }).toContain('[Exemple](https://example.com "mini")');
  await page.reload();
  await expect(editor.locator('a.link-card-mini')).toContainText('Exemple');

  // A left click opens the card, its size menu stays closed.
  const popup = page.waitForEvent('popup');
  await editor.locator('a.link-card').click();
  expect((await popup).url()).toContain('example.com');
  await expect(page.getByRole('button', { name: 'Hyperlien' })).toBeHidden();

  await editor.locator('a.link-card').click({ button: 'right' });
  await page.getByRole('button', { name: 'Hyperlien' }).click();
  await expect.poll(() => box.content(note.id), { timeout: 5000 }).toContain('[Exemple](https://example.com) ici');
});

test('a pasted address becomes a mini card', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} collé\n\nVoir`);
  await page.goto(`/notes/${note.id}`);
  const editor = page.locator('.ProseMirror');
  await cursorAtEnd(editor);
  await editor.evaluate((el) => {
    const data = new DataTransfer();
    data.setData('text/plain', 'https://example.com/page');
    el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }));
  });
  await expect(editor.locator('a.link-card-mini')).toContainText('example.com');
  await expect
    .poll(() => box.content(note.id), { timeout: 5000 })
    .toContain('[example.com](https://example.com/page "mini")');
});

test('an email is a link: typed, pasted or given to the link button', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} mail\n\nÉcrire à`);
  await page.goto(`/notes/${note.id}`);
  const editor = page.locator('.ProseMirror');
  await cursorAtEnd(editor, 'Écrire à');
  await page.keyboard.type(' tape@example.com ');
  await expect(editor.locator('a[href="mailto:tape@example.com"]')).toBeVisible();

  await editor.evaluate((el) => {
    const data = new DataTransfer();
    data.setData('text/plain', 'colle@example.com');
    el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }));
  });
  await expect(editor.locator('a.link-card-mini')).toContainText('colle@example.com');

  await page.getByRole('button', { name: 'Lien', exact: true }).click();
  await page.getByPlaceholder('https://… ou une adresse mail').fill('bouton@example.com');
  await page.getByRole('button', { name: 'Ajouter' }).click();
  await expect(editor.locator('a.link-card-mini').nth(1)).toContainText('bouton@example.com');
  await expect
    .poll(() => box.content(note.id), { timeout: 5000 })
    .toContain('[bouton@example.com](mailto:bouton@example.com "mini")');
});

// An agent or another device changes the open note while nothing typed here waits: the text follows live.
test('a note changed elsewhere while open shows the new text live', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} direct\n\nAvant`);
  const stream = page.waitForResponse('**/api/events');
  await page.goto(`/notes/${note.id}`);
  const editor = page.locator('.ProseMirror');
  await expect(editor.getByText('Avant')).toBeVisible();
  await stream;

  await box.api.patch(`/api/notes/${note.id}`, { data: { content: `# ${box.prefix} direct\n\nAprès` } });
  await expect(editor.getByText('Après')).toBeVisible();
});

// Changed on another device (#78): changes in different places merge on their own, both kept.
test('after a conflict, changes in different places merge on their own', async ({ page }) => {
  // The stream of changes cut (a phone asleep): the editor learns the change from the 409 of its save, not live.
  await page.route('**/api/events', (route) => route.abort());
  const note = await box.note(`# ${box.prefix} fusion\n\nTexte\n\nFin`);
  await page.goto(`/notes/${note.id}`);
  const editor = page.locator('.ProseMirror');
  await expect(editor.getByText('Texte')).toBeVisible();
  await box.api.patch(`/api/notes/${note.id}`, {
    data: { content: `# ${box.prefix} fusion\n\nTexte\n\nFin ailleurs` },
  });

  await cursorAtEnd(editor, 'Texte');
  await page.keyboard.type(' ici');
  await expect(page.getByText('les deux textes sont fusionnés').last()).toBeVisible();
  await expect(editor.getByText('Fin ailleurs')).toBeVisible();
  await expect
    .poll(() => box.content(note.id), { timeout: 5000 })
    .toBe(`# ${box.prefix} fusion\n\nTexte ici\n\nFin ailleurs`);
});

// The same line changed on both sides (#78): the dialog asks, the text typed here kept in the history as a conflict.
test('after a conflict in the same place, the dialog asks which text to keep', async ({ page }) => {
  // The stream of changes cut (a phone asleep): the editor learns the change from the 409 of its save, not live.
  await page.route('**/api/events', (route) => route.abort());
  const note = await box.note(`# ${box.prefix} conflit\n\nTexte`);
  await page.goto(`/notes/${note.id}`);
  const editor = page.locator('.ProseMirror');
  await expect(editor.getByText('Texte')).toBeVisible();
  await box.api.patch(`/api/notes/${note.id}`, { data: { content: `# ${box.prefix} conflit\n\nAilleurs` } });

  await cursorAtEnd(editor, 'Texte');
  await page.keyboard.type(' ici');
  const dialog = page.getByRole('dialog');
  await expect(dialog.getByRole('heading', { name: 'Conflits (1 à résoudre)' })).toBeVisible();
  await expect(dialog.getByRole('region', { name: 'Conflit 1' })).toContainText('Ailleurs');
  await dialog.getByRole('button', { name: 'Les deux' }).click();
  await dialog.getByRole('button', { name: 'Enregistrer' }).click();
  await expect
    .poll(() => box.content(note.id), { timeout: 5000 })
    .toBe(`# ${box.prefix} conflit\n\nTexte ici\n\nAilleurs`);
  // The history is read through the API of a Pro account: the text was kept whatever the plan.
  try {
    await box.api.patch('/api/me', { data: { plan: 'pro' } });
    const versions: { id: string; conflict: boolean }[] = await (
      await box.api.get(`/api/notes/${note.id}/versions`)
    ).json();
    const kept = versions.find((version) => version.conflict);
    const version = await (await box.api.get(`/api/notes/${note.id}/versions/${kept?.id}`)).json();
    expect(version.content).toContain('Texte ici');
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

// Past the API's 10 MB, the toast gives the limit in French, not the API's message (#58). The API's answer
// is faked: pasting 10 MB freezes the editor longer than a test.
test('a note too long says its limit', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} longue\n\nTexte`);
  await page.route(`**/api/notes/${note.id}`, (route) =>
    route.request().method() === 'PATCH'
      ? route.fulfill({ status: 413, json: { error: 'request body too large' } })
      : route.fallback(),
  );
  await page.goto(`/notes/${note.id}`);
  await page.locator('.ProseMirror').getByText('Texte').click();
  await page.keyboard.type(' long');
  await expect(page.getByText('La note est trop longue (10 Mo au plus)').first()).toBeVisible();
});

// A 1×1 PNG.
const PNG = 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=';

test('a pasted image is sent to the API, shown, and cited by the note', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} image\n\ntexte`);
  await page.goto(`/notes/${note.id}`);
  const editor = page.locator('.ProseMirror');
  await cursorAtEnd(editor);
  await editor.evaluate((element, png) => {
    const data = new DataTransfer();
    data.items.add(new File([Uint8Array.from(atob(png), (c) => c.charCodeAt(0))], 'point.png', { type: 'image/png' }));
    element.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }));
  }, PNG);

  const image = editor.locator('img[alt="point.png"]');
  await expect(image).toBeAttached();
  await expect.poll(() => image.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBe(1);
  await expect
    .poll(() => box.content(note.id), { timeout: 5000 })
    .toMatch(/!\[point\.png\]\(\/api\/files\/[0-9a-f-]{36}\)/);
});

test('the size of an image is picked over it and kept as the title of its markdown', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} taille\n\n![chat](https://x.org/chat.png "small")`);
  await page.goto(`/notes/${note.id}`);
  const image = page.locator('.ProseMirror img[alt="chat"]');
  await expect(image).toHaveClass(/note-image-small/);

  // A left click opens the image, a right click its size menu.
  const popup = page.waitForEvent('popup');
  await image.click();
  expect((await popup).url()).toContain('x.org/chat.png');
  await expect(page.getByRole('button', { name: 'Moyenne' })).toBeHidden();

  // A right click, or a Ctrl+click on a Mac, opens nothing.
  // Each click waits for the menu it leaves: on the CI a right click while the menu was closing opened nothing.
  const pages = page.context().pages().length;
  const medium = page.getByRole('button', { name: 'Moyenne' });
  await image.click({ button: 'right' });
  await expect(medium).toBeVisible();
  await image.click({ modifiers: ['Control'] });
  await expect(medium).toBeHidden();
  await image.click({ button: 'right' });
  await expect(medium).toBeVisible();
  expect(page.context().pages()).toHaveLength(pages);
  await page.getByRole('button', { name: 'Moyenne' }).click();
  await expect(image).toHaveClass(/note-image-medium/);
  await expect
    .poll(() => box.content(note.id), { timeout: 5000 })
    .toContain('![chat](https://x.org/chat.png "medium")');

  await page.getByRole('button', { name: 'Grande' }).click();
  await expect(image).toHaveClass(/note-image-large/);
  await expect.poll(() => box.content(note.id), { timeout: 5000 }).toContain('![chat](https://x.org/chat.png "large")');

  await page.getByRole('button', { name: "Taille d'origine" }).click();
  await expect(image).not.toHaveClass(/note-image/);
  await expect.poll(() => box.content(note.id), { timeout: 5000 }).toContain('![chat](https://x.org/chat.png)');
});

test('pinning from the menu lists the note in the sidebar', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} épinglée`);
  await page.goto(`/folders/${box.folder.id}`);
  await page
    .getByRole('main')
    .getByRole('link', { name: new RegExp(`${box.prefix} épinglée`) })
    .click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Épingler' }).click();
  const pinned = page.locator('section', { has: page.getByRole('heading', { name: 'Épinglées' }) });
  await expect(pinned.getByRole('link', { name: `${box.prefix} épinglée` })).toBeVisible();
  await box.api.patch(`/api/notes/${note.id}`, { data: { pinned: false } });
});

test("the note's footer pins and unpins it", async ({ page }) => {
  const note = await box.note(`# ${box.prefix} épinglée pied`);
  await page.goto(`/notes/${note.id}`);
  const pin = page.getByRole('button', { name: 'Épingler', exact: true });
  const pinned = page.locator('section', { has: page.getByRole('heading', { name: 'Épinglées' }) });
  await pin.click();
  await expect(pin).toHaveAttribute('aria-pressed', 'true');
  await expect(pinned.getByRole('link', { name: `${box.prefix} épinglée pied` })).toBeVisible();
  await pin.click();
  await expect(pin).toHaveAttribute('aria-pressed', 'false');
  await expect(pinned.getByRole('link', { name: `${box.prefix} épinglée pied` })).toBeHidden();
});

test('a locked note is read-only, in the editor and for the API, until unlocked', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} verrouillée`);
  await page.goto(`/notes/${note.id}`);
  const text = page.locator('.ProseMirror');
  await page.getByRole('button', { name: 'Verrouiller en lecture seule' }).click();
  await expect(text).toHaveAttribute('contenteditable', 'false');
  const refused = await box.api.patch(`/api/notes/${note.id}`, { data: { content: 'autre' } });
  expect(refused.status()).toBe(409);

  // The folder shows its padlock, in the list and on its card.
  await page.goto(`/folders/${box.folder.id}`);
  await expect(page.getByRole('main').getByLabel('Verrouillée')).toBeVisible();
  await expect(page.getByLabel('Verrouillée')).toHaveCount(2); // the folder row and Recent

  await page.getByRole('button', { name: /Rechercher/ }).click();
  await page.getByPlaceholder('Chercher une note, une action…').fill(`${box.prefix} verrouillée`);
  await expect(
    page.getByRole('option', { name: new RegExp(`${box.prefix} verrouillée`) }).getByLabel('Verrouillée'),
  ).toBeVisible();
  await page.keyboard.press('Escape');
  await page.goto(`/search?q=${encodeURIComponent(`${box.prefix} verrouillée`)}`);
  await expect(page.getByRole('main').getByLabel('Verrouillée')).toBeVisible();

  await box.api.patch(`/api/notes/${note.id}`, { data: { pinned: true } });
  await page.reload();
  await expect(page.getByLabel('Verrouillée')).toHaveCount(2); // the search result and Pinned

  await page.goto(`/notes/${note.id}`);
  await expect(text).toHaveAttribute('contenteditable', 'false');
  await page.getByRole('button', { name: 'Verrouiller en lecture seule' }).click();
  await expect(text).toHaveAttribute('contenteditable', 'true');
  await cursorAtEnd(text);
  await text.pressSequentially(' modifiée');
  await expect.poll(() => box.content(note.id), { timeout: 5000 }).toContain('modifiée');
});

test('a note left open does not overwrite the text written since on another device (#62)', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} deux appareils\n\nTexte`);
  await page.goto(`/notes/${note.id}`);
  const text = page.locator('.ProseMirror');
  await expect(text).toContainText('deux appareils');
  await box.api.patch(`/api/notes/${note.id}`, {
    data: { content: `# ${box.prefix} deux appareils\n\nTexte\n\ntéléphone` },
  });

  await cursorAtEnd(text, 'deux appareils'); // The title, a line away from the phone's paragraph: no conflict.
  await text.pressSequentially(' tablette');
  const toasts = page.getByRole('region', { name: /Notifications/ });
  await expect(toasts.getByText('les deux textes sont fusionnés', { exact: false })).toBeVisible();
  await expect.poll(() => box.content(note.id), { timeout: 5000 }).toContain('tablette');
  expect(await box.content(note.id)).toContain('téléphone');
});

// Locked on the other device, nothing merges: the toast offers to reload, the note keeps the other device's text.
test('a note locked since on another device is not overwritten, the toast offers to reload', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} verrouillée ailleurs`);
  await page.goto(`/notes/${note.id}`);
  const text = page.locator('.ProseMirror');
  await expect(text).toContainText('verrouillée ailleurs');
  await box.api.patch(`/api/notes/${note.id}`, {
    data: { content: `# ${box.prefix} verrouillée ailleurs\n\ntéléphone` },
  });
  await box.api.patch(`/api/notes/${note.id}`, { data: { readonly: true } });

  await cursorAtEnd(text);
  await text.pressSequentially(' tablette');
  const toasts = page.getByRole('region', { name: /Notifications/ });
  await expect(toasts.getByText('La note a changé sur un autre appareil', { exact: false })).toBeVisible();
  // The live banner, if it came first, takes 200 ms to leave: one button once it is gone.
  await expect(toasts.getByRole('button', { name: 'Recharger' })).toHaveCount(1);
  const content = await box.content(note.id);
  expect(content).toContain('téléphone');
  expect(content).not.toContain('tablette');
});

test('locking the phone sends the last words at once, and typing on afterwards still saves (#65)', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} verrou`);
  await page.clock.install(); // iOS freezes the 1.5 s timer: here it never runs on its own.
  await page.goto(`/notes/${note.id}`);
  const text = page.locator('.ProseMirror');
  await expect(text).toContainText('verrou');
  const visibility = (state: string) =>
    page.evaluate((state) => {
      Object.defineProperty(document, 'visibilityState', { value: state, configurable: true });
      document.dispatchEvent(new Event('visibilitychange'));
    }, state);

  await cursorAtEnd(text);
  await text.pressSequentially(' caché');
  await visibility('hidden');
  await expect.poll(() => box.content(note.id)).toContain('caché');

  await visibility('visible');
  await text.pressSequentially(' revenu');
  await page.clock.runFor(2000);
  await expect.poll(() => box.content(note.id)).toContain('caché revenu');
});

test('the last words that fail to go when the phone locks are sent again once it is back (#90)', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} panne`);
  await page.clock.install();
  await page.goto(`/notes/${note.id}`);
  const text = page.locator('.ProseMirror');
  await expect(text).toContainText('panne');
  const visibility = (state: string) =>
    page.evaluate((state) => {
      Object.defineProperty(document, 'visibilityState', { value: state, configurable: true });
      document.dispatchEvent(new Event('visibilitychange'));
    }, state);

  await cursorAtEnd(text);
  await text.pressSequentially(' perdu');
  const offline = (route: Route) => (route.request().method() === 'PATCH' ? route.abort() : route.fallback());
  await page.route('**/api/notes/*', offline);
  const aborted = page.waitForEvent('requestfailed', (request) => request.method() === 'PATCH');
  await visibility('hidden');
  await aborted;
  expect(await box.content(note.id)).not.toContain('perdu');

  await page.unroute('**/api/notes/*', offline);
  await visibility('visible');
  await page.clock.runFor(2000);
  await expect.poll(() => box.content(note.id)).toContain('perdu');
});

test('a save that fails while offline goes once the network is back, without typing (#259)', async ({
  page,
  context,
}) => {
  const note = await box.note(`# ${box.prefix} coupure`);
  await page.goto(`/notes/${note.id}`);
  const text = page.locator('.ProseMirror');
  await expect(text).toContainText('coupure');

  await cursorAtEnd(text);
  await context.setOffline(true);
  const failed = page.waitForEvent('requestfailed', (request) => request.method() === 'PATCH');
  await text.pressSequentially(' retrouvé');
  await failed;
  expect(await box.content(note.id)).not.toContain('retrouvé');

  await context.setOffline(false);
  await expect.poll(() => box.content(note.id)).toContain('retrouvé');
});

// The phone kills the tab offline: the text typed was refused, and the send of the page leaving fails too (its keepalive
// goes from the browser once the page is closed, past the routes: fetch fails here instead). The PATCHes stay cut, the
// reads load again (no service worker in this suite).
test('a text unsent survives a tab killed and goes once the network is back (#265)', async ({ page, context }) => {
  const note = await box.note(`# ${box.prefix} rechargée`);
  const cut = (route: Route) => (route.request().method() === 'PATCH' ? route.abort() : route.fallback());
  await context.route('**/api/notes/*', cut);
  await page.goto(`/notes/${note.id}`);
  let text = page.locator('.ProseMirror');
  await expect(text).toContainText('rechargée');
  await cursorAtEnd(text);
  const failed = page.waitForEvent('requestfailed', (request) => request.method() === 'PATCH');
  await text.pressSequentially(' gardé');
  await failed;
  await page.evaluate(() => (window.fetch = () => Promise.reject(new TypeError('offline'))));
  await page.close();

  const again = await context.newPage();
  await again.goto(`/notes/${note.id}`);
  text = again.locator('.ProseMirror');
  await expect(text).toContainText('gardé');
  await expect(again.getByText('Non enregistré')).toBeVisible(); // Sent again at the opening, refused again.
  expect(await box.content(note.id)).not.toContain('gardé');

  await context.unroute('**/api/notes/*', cut);
  await context.setOffline(true);
  await context.setOffline(false);
  await expect.poll(() => box.content(note.id)).toContain('gardé');
  await expect
    .poll(() => again.evaluate(() => Object.keys(localStorage).filter((key) => key.startsWith('draft:'))))
    .toEqual([]);
});

test('a note over 64 KiB still sends its last words when hidden (keepalive limit)', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} longue\n\n${'mot '.repeat(20_000)}fin`);
  await page.clock.install();
  await page.goto(`/notes/${note.id}`);
  const text = page.locator('.ProseMirror');
  await expect(text).toContainText('fin');
  await cursorAtEnd(text);
  await text.pressSequentially(' dernier');
  await page.evaluate(() => {
    Object.defineProperty(document, 'visibilityState', { value: 'hidden', configurable: true });
    document.dispatchEvent(new Event('visibilitychange'));
  });
  await expect.poll(() => box.content(note.id)).toContain('dernier');
});

// A full navigation fires pagehide without the router guard; the frozen clock leaves the last words to saveOnClose (#70).
test('closing the page sends the last words of an open note', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} fermée`);
  await page.clock.install();
  await page.goto(`/notes/${note.id}`);
  const text = page.locator('.ProseMirror');
  await expect(text).toContainText('fermée');
  await cursorAtEnd(text);
  await text.pressSequentially(' dernier');
  await page.goto('about:blank');
  await expect.poll(() => box.content(note.id)).toContain('dernier');
});

test('closing the page creates the new note typed in it', async ({ page }) => {
  await page.clock.install();
  await page.goto(`/notes/new?parent=${box.folder.id}`);
  await page.locator('.ProseMirror').click();
  await page.keyboard.type(`${box.prefix} nouvelle`);
  await page.goto('about:blank');
  await expect
    .poll(async () => {
      const items: { title: string }[] = await (await box.api.get(`/api/items?parent=${box.folder.id}`)).json();
      return items.map((item) => item.title);
    })
    .toContain(`${box.prefix} nouvelle`);
});

test('closing the page trashes the note emptied in it', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} vidée`);
  await page.clock.install();
  await page.goto(`/notes/${note.id}`);
  const text = page.locator('.ProseMirror');
  await expect(text).toContainText('vidée');
  await text.click();
  await text.press('ControlOrMeta+a');
  await text.press('Backspace');
  await page.goto('about:blank');
  await expect
    .poll(async () => {
      const trashed: { id: string }[] = await (await box.api.get('/api/trash')).json();
      return trashed.some((item) => item.id === note.id);
    })
    .toBe(true);
  await box.api.delete(`/api/trash/${note.id}`);
});

// In system mode the OS decides: the sidebar has no theme button. Set back to light, as every run expects.
test('N opens a new note in the current folder, the theme button switches to dark', async ({ page }) => {
  try {
    await box.api.patch('/api/me', { data: { color_mode: 'system' } });
    await page.goto(`/folders/${box.folder.id}`);
    await expect(page.getByRole('heading', { name: box.prefix })).toBeVisible();
    await expect(page.getByRole('button', { name: /Thème (sombre|clair)/ })).toHaveCount(0);

    await box.api.patch('/api/me', { data: { color_mode: 'light' } });
    await page.reload();
    await expect(page.getByRole('heading', { name: box.prefix })).toBeVisible();
    await page.keyboard.press('Alt+n');
    await expect(page).toHaveURL(new RegExp(`/notes/new\\?parent=${box.folder.id}`));

    await page.getByRole('button', { name: 'Thème sombre' }).click();
    await expect(page.locator('html')).toHaveClass(/dark/);
    await page.getByRole('button', { name: 'Thème clair' }).click();
  } finally {
    await box.api.patch('/api/me', { data: { color_mode: 'light' } });
  }
});

test('< > & are saved as typed, not as HTML entities', async ({ page }) => {
  await page.goto(`/notes/new?parent=${box.folder.id}`);
  await page.locator('.ProseMirror').click();
  await page.keyboard.type('a >> b & c < d');
  // The note exists only after the editor's first save, which moves the page to its URL (#231).
  await expect(page).toHaveURL(/\/notes\/[0-9a-f-]{36}$/);
  const id = new URL(page.url()).pathname.split('/').pop()!;
  await expect.poll(() => box.content(id), { timeout: 5000 }).toBe('a >> b & c < d');
});

// Pro: the palette moves the open note, and its path under the text follows.
test('the Pro palette moves the open note', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} moved`);
  const sub = await (await box.api.post('/api/folders', { data: { title: 'sub', parent_id: box.folder.id } })).json();
  try {
    await box.api.patch('/api/me', { data: { plan: 'pro' } });
    await page.goto(`/notes/${note.id}`);
    await expect(page.locator('.ProseMirror')).toContainText('moved');
    await page.keyboard.press('ControlOrMeta+k');
    await page.getByRole('option', { name: 'Déplacer vers…' }).click();
    await page.getByPlaceholder('Chercher une note, une action…').fill(`${box.prefix}/sub`);
    await page.getByRole('option', { name: 'sub' }).filter({ hasText: box.prefix }).click();
    await expect(
      page.getByRole('navigation', { name: "Fil d'Ariane" }).getByRole('link', { name: 'sub' }),
    ).toBeVisible();
    const moved = await (await box.api.get(`/api/notes/${note.id}`)).json();
    expect(moved.item.parent_id).toBe(sub.id);
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

// Pro: the palette renames the open note through its first heading, in the editor and in the source mode, where the word count is hidden.
test('the Pro palette renames the open note', async ({ page }) => {
  const note = await box.note(`intro\n\n## ${box.prefix} old\n\ntext`);
  const rename = async (title: string) => {
    await page.keyboard.press('ControlOrMeta+k');
    await page.getByRole('option', { name: 'Renommer' }).click();
    await page.getByRole('dialog').getByRole('textbox').fill(title);
    await page.getByRole('dialog').getByRole('button', { name: 'Renommer' }).click();
  };
  try {
    await box.api.patch('/api/me', { data: { plan: 'pro' } });
    await page.goto(`/notes/${note.id}`);
    await expect(page.locator('.ProseMirror')).toContainText('old');
    await rename(`${box.prefix} new`);
    await expect(page.locator('.ProseMirror h2')).toHaveText(`${box.prefix} new`);
    await expect.poll(() => box.content(note.id), { timeout: 5000 }).toBe(`intro\n\n## ${box.prefix} new\n\ntext`);
    // The Pro word count belongs to the editor: hidden in the source mode.
    // Visible only: the footer measures its row from an unseen copy.
    const words = page.getByText(/\d+ mots?$/).filter({ visible: true });
    await expect(words).toBeVisible();
    await page.getByRole('button', { name: 'Mode source' }).click();
    await expect(words).toBeHidden();
    await rename(`${box.prefix} source`);
    await expect
      .poll(() => sourceText(page.getByRole('textbox', { name: 'Mode source' })))
      .toBe(`intro\n\n## ${box.prefix} source\n\ntext`);
    await expect(page).toHaveTitle(new RegExp(`${box.prefix} source`));
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

// The source mode, for everyone: the markdown as text, saves what is typed there, and the editor starts from it.
test('the source mode edits the markdown', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} source\n\n**gras**`);
  await page.goto(`/notes/${note.id}`);
  await expect(page.locator('.ProseMirror')).toContainText('gras');
  await page.getByRole('button', { name: 'Mode source' }).click();
  const source = page.getByRole('textbox', { name: 'Mode source' });
  await expect.poll(() => sourceText(source)).toBe(`# ${box.prefix} source\n\n**gras**`);
  await source.fill(`# ${box.prefix} source\n\n**gras**\n\n- [ ] tâche`);
  await expect.poll(() => box.content(note.id), { timeout: 5000 }).toContain('- [ ] tâche');
  await page.getByRole('button', { name: 'Mode source' }).click();
  await expect(page.locator('.ProseMirror input[type="checkbox"]')).toBeVisible();
});

// Cmd+Shift+E switches modes even while typing in either editor.
test('Cmd+Shift+E switches between the editor and the source mode', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} shortcut\n\n**gras**`);
  await page.goto(`/notes/${note.id}`);
  await page.locator('.ProseMirror').getByText('gras').click();
  await page.keyboard.press('ControlOrMeta+Shift+e');
  const source = page.getByRole('textbox', { name: 'Mode source' });
  await expect.poll(() => sourceText(source)).toBe(`# ${box.prefix} shortcut\n\n**gras**`);
  await expect(source).toBeFocused();
  await page.keyboard.press('ControlOrMeta+Shift+e');
  await expect(page.locator('.ProseMirror strong')).toHaveText('gras');
  await expect(page.locator('.ProseMirror code')).toHaveCount(0);
});

// The reason the source mode is a code editor (#112): one cursor per occurrence, which the rich editor cannot carry.
test('Ctrl+G adds a cursor on the next occurrence of the source mode, Ctrl+Shift+G on all of them', async ({
  page,
}) => {
  const note = await box.note('foo bar\n\nfoo baz\n\nfoo qux');
  await page.goto(`/notes/${note.id}`);
  await expect(page.locator('.ProseMirror')).toContainText('foo bar');
  await page.getByRole('button', { name: 'Mode source' }).click();
  const source = page.getByRole('textbox', { name: 'Mode source' });
  await source.click();
  await page.keyboard.press('ControlOrMeta+Home');
  for (let i = 0; i < 3; i++) await page.keyboard.press('Shift+ArrowRight'); // The first foo selected.
  await page.keyboard.press('ControlOrMeta+d');
  await page.keyboard.press('Control+g'); // The way out of Safari, which keeps Cmd+D for its bookmarks.
  await page.keyboard.type('xxx');
  await expect.poll(() => sourceText(source)).toBe('xxx bar\n\nxxx baz\n\nxxx qux');
  await expect.poll(() => box.content(note.id), { timeout: 5000 }).toBe('xxx bar\n\nxxx baz\n\nxxx qux');

  // Ctrl+Shift+G takes every occurrence at once.
  await page.keyboard.press('ControlOrMeta+Home');
  for (let i = 0; i < 3; i++) await page.keyboard.press('Shift+ArrowRight');
  await page.keyboard.press('Control+Shift+g');
  await page.keyboard.type('yyy');
  await expect.poll(() => sourceText(source)).toBe('yyy bar\n\nyyy baz\n\nyyy qux');
});

// The history is never empty: the current text is its newest version.
test('the empty Pro context panel explains the related notes, the history lists the current text', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} history empty\n\nfirst`);
  try {
    await box.api.patch('/api/me', { data: { plan: 'pro' } });
    await page.goto(`/notes/${note.id}`);
    await expect(page.getByText("Aucune note liée pour l'instant.")).toBeVisible();
    const panel = page.getByRole('region', { name: 'Historique des versions' });
    await expect(panel.getByRole('button', { name: 'Historique (1)' })).toBeVisible();
    await expect(panel.getByRole('button', { name: /\d{2}:\d{2}/ })).toHaveCount(1);
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

// A phone has no panel: the history opens from the footer's button.
test('on a phone the Pro history opens from the footer', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} history phone\n\nfirst`);
  try {
    await box.api.patch('/api/me', { data: { plan: 'pro' } });
    await page.setViewportSize({ width: 390, height: 800 });
    await page.goto(`/notes/${note.id}`);
    // The phone's width folds the history button into ⋯.
    await page.locator('footer').getByRole('button', { name: 'Plus d’outils' }).click();
    await page.getByRole('menuitem', { name: 'Historique des versions' }).click();
    await expect(
      page.getByRole('dialog', { name: 'Historique des versions' }).getByRole('button', { name: /\d{2}:\d{2}/ }),
    ).toHaveCount(1);
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

// #154: the next note is read before it replaces the one shown, the panel keeps the previous related notes and graph meanwhile.
test('going from a note to another never empties the toolbar, the footer or the panel', async ({ page }) => {
  const target = await box.note(`# ${box.prefix} target\n\n#${box.prefix}-tag`);
  const source = await box.note(
    `# ${box.prefix} source\n\n[${box.prefix} target](note:${target.id}) #${box.prefix}-tag`,
  );
  try {
    await box.api.patch('/api/me', { data: { plan: 'pro' } });
    await page.goto(`/notes/${source.id}`);
    await expect(page.locator('#context-panel').getByText(/Notes liées/)).toBeVisible();
    await expect(page.locator('#context-panel section').getByText('Graphe')).toBeVisible();

    // Slow answers for the target, so a blink has the time to show.
    await page.route(new RegExp(`/api/notes/${target.id}(/neighbors|/graph)?$`), async (route) => {
      await new Promise((resolve) => setTimeout(resolve, 500));
      await route.continue();
    });
    await page.evaluate(() => {
      const panel = () => document.querySelector('#context-panel');
      const parts: Record<string, () => unknown> = {
        toolbar: () => document.querySelector('article [role=toolbar]'),
        footer: () => document.querySelector('article footer'),
        outline: () => panel()?.querySelector('nav'),
        related: () => panel()?.textContent?.includes('Notes liées'),
        graph: () => panel()?.querySelector('section svg, section canvas'),
      };
      const missing = new Set<string>();
      (window as unknown as { missing: Set<string> }).missing = missing;
      new MutationObserver(() => {
        for (const [name, shown] of Object.entries(parts)) if (!shown()) missing.add(name);
      }).observe(document.body, { childList: true, subtree: true });
    });

    await page.locator(`.ProseMirror a[data-note="${target.id}"]`).click();
    await expect(page).toHaveURL(`/notes/${target.id}`);
    await expect(page.locator('.ProseMirror')).toContainText(`${box.prefix} target`);
    await expect(
      page.locator('#context-panel').getByRole('link', { name: new RegExp(`${box.prefix} source`) }),
    ).toBeVisible();
    expect(await page.evaluate(() => [...(window as unknown as { missing: Set<string> }).missing])).toEqual([]);
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

// Pro (#61): the text replaced by an edit is kept, and restoring it saves it back.
test('the Pro history restores an earlier version', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} history\n\nfirst`);
  await box.api.patch(`/api/notes/${note.id}`, { data: { content: `# ${box.prefix} history\n\nsecond` } });
  try {
    await box.api.patch('/api/me', { data: { plan: 'pro' } });
    await page.goto(`/notes/${note.id}`);
    await expect(page.locator('.ProseMirror')).toContainText('second');
    // The context panel lists the versions on a wide screen, the current text first: a click shows one.
    const panel = page.getByRole('region', { name: 'Historique des versions' });
    // As git shows a commit: what the current text changed from the version before it.
    await panel
      .getByRole('button', { name: /\d{2}:\d{2}/ })
      .first()
      .click();
    await expect(page.getByRole('dialog').locator('del')).toContainText('first');
    await expect(page.getByRole('dialog').locator('ins')).toContainText('second');
    await page.getByRole('button', { name: 'Annuler' }).click();
    await panel
      .getByRole('button', { name: /\d{2}:\d{2}/ })
      .nth(1)
      .click();
    await expect(page.getByRole('dialog')).toContainText('first');
    // Compared with the text as saved (#78): the version's line struck, the text's underlined.
    await page.getByRole('button', { name: 'Comparer au texte actuel' }).click();
    await expect(page.getByRole('dialog').locator('del')).toContainText('first');
    await expect(page.getByRole('dialog').locator('ins')).toContainText('second');
    await page.getByRole('button', { name: 'Restaurer cette version' }).click();
    await expect(page.locator('.ProseMirror')).toContainText('first');
    await expect.poll(() => box.content(note.id), { timeout: 5000 }).toBe(`# ${box.prefix} history\n\nfirst`);
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

// A fork: the version becomes a new note in the same folder, the note itself left as it is.
test('the Pro history forks an earlier version into a new note', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} fork\n\nfirst #${box.prefix}-old`);
  await box.api.patch(`/api/notes/${note.id}`, {
    data: { content: `# ${box.prefix} fork\n\nsecond #${box.prefix}-new` },
  });
  try {
    await box.api.patch('/api/me', { data: { plan: 'pro' } });
    await page.goto(`/notes/${note.id}`);
    await page
      .getByRole('region', { name: 'Historique des versions' })
      .getByRole('button', { name: /\d{2}:\d{2}/ })
      .nth(1)
      .click();
    await expect(page.getByRole('dialog')).toContainText('first');
    await page.getByRole('button', { name: 'Nouvelle note depuis cette version' }).click();
    await expect(page).not.toHaveURL(new RegExp(note.id));
    await expect(page.getByRole('button', { name: 'Fusionner', exact: true })).toBeVisible();
    await expect(page.locator('.ProseMirror')).toContainText(`${box.prefix} fork`);
    await expect(page.locator('.ProseMirror')).toContainText('first');
    // The copy carries the tags of that version, not those the note wears today (#115).
    const copy = page.url().split('/').pop()!;
    const copied = await box.content(copy);
    expect(copied).toContain(`#${box.prefix}-old`);
    expect(copied).not.toContain(`#${box.prefix}-new`);
    expect(await box.content(note.id)).toBe(`# ${box.prefix} fork\n\nsecond #${box.prefix}-new`);
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

// A note never edited, one just imported too, has no version: its current text forks all the same.
test('the Pro history forks the current text of a note never edited', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} fresh\n\nonly`);
  try {
    await box.api.patch('/api/me', { data: { plan: 'pro' } });
    await page.goto(`/notes/${note.id}`);
    await page
      .getByRole('region', { name: 'Historique des versions' })
      .getByRole('button', { name: /\d{2}:\d{2}/ })
      .first()
      .click();
    await expect(page.getByRole('dialog')).toContainText('only');
    await expect(page.getByRole('button', { name: 'Restaurer cette version' })).toBeDisabled();
    await page.getByRole('button', { name: 'Nouvelle note depuis cette version' }).click();
    await expect(page).not.toHaveURL(new RegExp(note.id));
    await expect(page.getByRole('button', { name: 'Fusionner', exact: true })).toBeVisible();
    await expect(page.locator('.ProseMirror')).toContainText(`${box.prefix} fresh`);
    await expect(page.locator('.ProseMirror')).toContainText('only');
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

// The base plan forks from the note's menu, without the history; the note merges the fork from its family tree, the
// dialog showing the change and trashing the copy, then the merge undone from the tree brings the copy back.
test('a note forks from its menu, merges the fork and undoes the merge from its tree on the base plan', async ({
  page,
}) => {
  const note = await box.note(`# ${box.prefix} toolbar\n\nun`);
  await page.goto(`/notes/${note.id}`);
  await forkFromMenu(page, note.id);
  await expect(page).not.toHaveURL(new RegExp(note.id));
  const copy = page.url().split('/').pop()!;
  // The fork keeps the title, its number on its bar.
  expect(await box.content(copy)).toBe(`# ${box.prefix} toolbar\n\nun`);
  await box.api.patch(`/api/notes/${copy}`, { data: { content: `${await box.content(copy)}\n\ndeux` } });
  await page.goto(`/notes/${note.id}`);
  await treeAction(page, copy, 'Fusionner');
  const dialog = page.getByRole('dialog');
  await expect(dialog.locator('ins')).toHaveText('deux');
  await dialog.getByRole('checkbox', { name: 'Mettre la branche à la corbeille' }).check();
  await dialog.getByRole('button', { name: 'Fusionner' }).click();
  await expect(page.getByText("Branche fusionnée dans l'original et mise à la corbeille").first()).toBeVisible();
  await expect(page).toHaveURL(new RegExp(note.id));
  await expect(page.locator('.ProseMirror')).toContainText('deux');
  expect(await box.content(note.id)).toBe(`# ${box.prefix} toolbar\n\nun\n\ndeux`);
  expect((await box.api.get(`/api/notes/${copy}`)).status()).toBe(404);

  await treeAction(page, note.id, 'Annuler la dernière fusion');
  await expect(page.getByText('Fusion annulée').first()).toBeVisible();
  await expect(page.locator('.ProseMirror')).not.toContainText('deux');
  expect(await box.content(note.id)).toBe(`# ${box.prefix} toolbar\n\nun`);
  expect((await box.api.get(`/api/notes/${copy}`)).status()).toBe(200);
});

// A fork takes in what changed in its note (#180): a conflict resolved with the copy, the copy keeping its title, and the
// next merge replays none of the original's changes.
test('a fork updates from its original, a conflict kept with the copy, then merges back', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} rebase\n\nun\n\ndeux`);
  await page.goto(`/notes/${note.id}`);
  await forkFromMenu(page, note.id);
  await expect(page).not.toHaveURL(new RegExp(note.id));
  const copy = page.url().split('/').pop()!;
  const forked = await box.content(copy);
  await box.api.patch(`/api/notes/${copy}`, { data: { content: forked.replace(/^un$/m, 'un copie') } });
  await box.api.patch(`/api/notes/${note.id}`, {
    data: { content: `# ${box.prefix} rebase\n\nun origine\n\ndeux origine` },
  });
  await page.reload();
  await page.getByRole('button', { name: 'Tirer', exact: true }).click();
  const dialog = page.getByRole('dialog');
  await expect(dialog.getByRole('region', { name: 'Conflit 1' })).toContainText('un origine');
  await dialog.getByRole('button', { name: 'Garder la branche' }).click();
  await dialog.getByRole('button', { name: 'Enregistrer' }).click();
  await expect(page.getByText("Changements de l'original récupérés dans la branche").first()).toBeVisible();
  await expect(page.locator('.ProseMirror')).toContainText('deux origine');
  const rebased = forked.replace(/^un$/m, 'un copie').replace(/^deux$/m, 'deux origine');
  await expect.poll(() => box.content(copy)).toBe(rebased);

  await mergeFromFork(page, copy);
  await page.getByRole('dialog').getByRole('button', { name: 'Fusionner' }).click();
  await expect(page.getByText("Branche fusionnée dans l'original").first()).toBeVisible();
  expect(await box.content(note.id)).toBe(`# ${box.prefix} rebase\n\nun copie\n\ndeux origine`);
});

// A note's context menu, on its link in the sidebar, forks it.
async function forkFromMenu(page: Page, id: string) {
  await page.locator(`a[href="/notes/${id}"]`).first().click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Nouvelle branche de cette note' }).click();
}

// A row's context menu in the family tree, under the related notes, opened in the footer on the base plan.
async function treeAction(page: Page, id: string, name: string) {
  // The trigger wrapping the button carries the state.
  const related = page.locator('[aria-expanded]', { has: page.getByRole('button', { name: /^Notes liées/ }) });
  if ((await related.getAttribute('aria-expanded')) !== 'true') await related.click();
  await page.locator(`[data-branch="${id}"]`).click({ button: 'right' });
  await page.getByRole('menuitem', { name }).click();
}

// A fork merges from the header of its tree, under the related notes, opened by itself on a fork.
async function mergeFromFork(page: Page, fork: string) {
  await page.goto(`/notes/${fork}`);
  await page.getByRole('button', { name: 'Fusionner', exact: true }).click();
}

// A fork merges back into its note (Pro): the fork's changes and the note's own, the note keeping its title.
async function forkAndMerge(
  page: Page,
  name: string,
  fork: (text: string) => string,
  original: (text: string) => string,
  resolve?: (dialog: Locator) => Promise<void>,
  merged = true,
) {
  const note = await box.note(`# ${box.prefix} ${name}\n\nun\n\ndeux`);
  await page.goto(`/notes/${note.id}`);
  await page
    .getByRole('region', { name: 'Historique des versions' })
    .getByRole('button', { name: /\d{2}:\d{2}/ })
    .first()
    .click();
  await page.getByRole('button', { name: 'Nouvelle note depuis cette version' }).click();
  await expect(page).not.toHaveURL(new RegExp(note.id));
  const copy = page.url().split('/').pop()!;
  await box.api.patch(`/api/notes/${copy}`, { data: { content: fork(await box.content(copy)) } });
  await box.api.patch(`/api/notes/${note.id}`, { data: { content: original(await box.content(note.id)) } });
  await mergeFromFork(page, copy);
  if (resolve) await resolve(page.getByRole('dialog'));
  if (!merged) return note.id;
  await page.getByRole('dialog').getByRole('button', { name: 'Fusionner', exact: true }).click();
  await expect(page.getByText("Branche fusionnée dans l'original").first()).toBeVisible();
  return note.id;
}

test('the Pro history merges a fork back, changes on both sides kept with the original title', async ({ page }) => {
  try {
    await box.api.patch('/api/me', { data: { plan: 'pro' } });
    const id = await forkAndMerge(
      page,
      'merge',
      (text) => text.replace(/^un$/m, 'un copie'),
      (text) => text.replace(/^deux$/m, 'deux origine'),
    );
    expect(await box.content(id)).toBe(`# ${box.prefix} merge\n\nun copie\n\ndeux origine`);
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

test('the Pro history merges a fork back, a conflict resolved with the copy', async ({ page }) => {
  try {
    await box.api.patch('/api/me', { data: { plan: 'pro' } });
    const id = await forkAndMerge(
      page,
      'merge conflit',
      (text) => text.replace(/^un$/m, 'un copie'),
      (text) => text.replace(/^un$/m, 'un origine'),
      async (dialog) => {
        const conflict = dialog.getByRole('region', { name: 'Conflit 1' });
        await expect(conflict).toContainText('un origine');
        // Line by line: the arrow takes the copy's line into the result, then the choice keeps only the copy.
        await conflict.getByRole('button', { name: 'Prendre cette ligne' }).first().click();
        await expect(conflict.getByLabel('Résultat')).toHaveText('un copie');
        await dialog.getByRole('button', { name: 'Garder la branche' }).click();
        await dialog.getByRole('button', { name: 'Enregistrer' }).click();
      },
    );
    expect(await box.content(id)).toBe(`# ${box.prefix} merge conflit\n\nun copie\n\ndeux`);
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

test('the Pro history merges a fork back, cancelled in the conflicts dialog with nothing saved', async ({ page }) => {
  try {
    await box.api.patch('/api/me', { data: { plan: 'pro' } });
    const id = await forkAndMerge(
      page,
      'merge annulé',
      (text) => text.replace(/^un$/m, 'un copie'),
      (text) => text.replace(/^un$/m, 'un origine'),
      async (dialog) => {
        await dialog.getByRole('button', { name: 'Annuler' }).click();
        await expect(dialog).toBeHidden();
      },
      false,
    );
    expect(await box.content(id)).toBe(`# ${box.prefix} merge annulé\n\nun origine\n\ndeux`);
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

// Without the Pro mode the editor still reads and writes tables and callouts: editing a note keeps the ones written elsewhere.
test('without Pro, editing a note keeps its table and callout', async ({ page }) => {
  const markdown = `# ${box.prefix} blocs\n\n| a | b |\n| --- | --- |\n| 1 | 2 |\n\n> [!note]\n> encadré`;
  const note = await box.note(markdown);
  await box.api.patch('/api/me', { data: { plan: 'base' } });
  await page.goto(`/notes/${note.id}`);
  await expect(page.locator('.ProseMirror table')).toBeVisible();
  await cursorAtEnd(page.locator('.ProseMirror'), `${box.prefix} blocs`);
  await page.keyboard.type(' fin');
  await expect.poll(() => box.content(note.id), { timeout: 5000 }).toContain('blocs fin');
  const saved = await box.content(note.id);
  expect(saved).toContain('> [!note]\n> encadré');
  expect(saved).toMatch(/\| a +\| b +\|/);
});

test.describe('on a touch screen', () => {
  test.use({ hasTouch: true });

  test('a toolbar button selects the whole note', async ({ page }) => {
    const note = await box.note(`# ${box.prefix} tout\n\nun\n\ndeux`);
    await page.goto(`/notes/${note.id}`);
    await page.getByRole('button', { name: 'Tout sélectionner' }).click();
    await expect.poll(() => page.evaluate(() => getSelection()?.toString())).toMatch(/tout[\s\S]*un[\s\S]*deux/);
  });

  test('toolbar buttons undo and redo the typing', async ({ page }) => {
    const note = await box.note(`# ${box.prefix} annuler`);
    await page.goto(`/notes/${note.id}`);
    await cursorAtEnd(page.locator('.ProseMirror'), `${box.prefix} annuler`);
    await page.keyboard.type(' faute');
    await page.getByRole('button', { name: 'Annuler' }).click();
    await expect(page.locator('.ProseMirror')).not.toContainText('faute');
    await page.getByRole('button', { name: 'Rétablir' }).click();
    await expect(page.locator('.ProseMirror')).toContainText('faute');
  });

  // As on GitHub, the tools a phone's width cannot hold go into a ⋯ menu at the toolbar's end.
  test('on a phone the tools that do not fit are in the ⋯ menu', async ({ page }) => {
    await page.setViewportSize({ width: 360, height: 740 });
    const note = await box.note(`# ${box.prefix} menu\n\ntexte`);
    await page.goto(`/notes/${note.id}`);
    await expect(page.getByRole('button', { name: 'Vider la note' })).toBeHidden();
    await page.getByRole('button', { name: 'Plus d’outils' }).click();
    await page.getByRole('menuitem', { name: 'Vider la note' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Vider la note' }).click();
    await expect(page.locator('.ProseMirror')).not.toContainText('texte');
  });

  // The footer's buttons fold the same way, the word count and the status stay.
  test('on a phone the footer buttons that do not fit are in its ⋯ menu', async ({ page }) => {
    // Narrower than a phone: at 280 the base plan's three buttons fit beside the tag's icon on Linux.
    await page.setViewportSize({ width: 240, height: 700 });
    const note = await box.note(`# ${box.prefix} pied\n\ntexte`);
    await page.goto(`/notes/${note.id}`);
    const footer = page.locator('footer');
    const more = footer.getByRole('button', { name: 'Plus d’outils' });
    await expect(more).toBeVisible();
    await expect(footer.getByRole('button', { name: 'Mode source' })).toBeHidden();
    await more.click();
    await page.getByRole('menuitem', { name: 'Mode source' }).click();
    await expect(page.getByRole('textbox', { name: 'Mode source' })).toBeVisible();
  });

  // On a phone back and forward are in the path's menu, under the folders, nearest the thumb.
  test('on a phone the path menu goes back and forward', async ({ page }) => {
    await page.setViewportSize({ width: 360, height: 740 });
    const note = await box.note(`# ${box.prefix} retour`);
    await page.goto(`/notes/${note.id}`);
    const path = page.getByRole('button', { name: "Fil d'Ariane" });
    // A page load starts a history of its own: the folder is opened from the menu, inside the app.
    await path.click();
    await page.getByRole('menuitem', { name: box.prefix }).click();
    await expect(page).toHaveURL(/\/folders\//);
    await path.click();
    await page.getByRole('menu').getByRole('button', { name: 'Précédent' }).click();
    await expect(page).toHaveURL(new RegExp(note.id));
    await path.click();
    await page.getByRole('menu').getByRole('button', { name: 'Suivant' }).click();
    await expect(page).toHaveURL(/\/folders\//);
  });

  test('a toolbar button empties the note once confirmed', async ({ page }) => {
    const note = await box.note(`# ${box.prefix} vider\n\ntexte`);
    await page.goto(`/notes/${note.id}`);
    await page.getByRole('button', { name: 'Vider la note' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Vider la note' }).click();
    await expect(page.locator('.ProseMirror')).not.toContainText('texte');
    // The dialog gives the focus back to the editor after it closes: typing before that loses the first key.
    await expect(page.locator('.ProseMirror')).toBeFocused();
    // An empty note is not saved: what is typed next replaces the text.
    await page.keyboard.type('neuf');
    await expect.poll(() => box.content(note.id), { timeout: 5000 }).toBe('neuf');
  });
});

// Cmd+F searches the rendered text, counts the matches, then replaces them all in the markdown.
test('the search bar finds and replaces in the note (#113)', async ({ page }) => {
  const note = await box.note(`# ${box.prefix} search\n\nfoo bar foo\n\n\`\`\`js\nfoo()\n\`\`\``);
  await page.goto(`/notes/${note.id}`);
  const editor = page.locator('.ProseMirror');
  await cursorAtEnd(editor);
  await page.keyboard.press('ControlOrMeta+f');
  await page.getByRole('textbox', { name: 'Chercher' }).fill('foo');
  await expect(editor.locator('.ProseMirror-search-match')).toHaveCount(3);
  await page.getByRole('textbox', { name: 'Chercher' }).press('Enter');
  await expect(page.getByText(/^[1-3]\/3$/)).toBeVisible();
  await page.getByRole('textbox', { name: 'Remplacer' }).fill('baz');
  await page.getByRole('button', { name: 'tout remplacer' }).click();
  await expect
    .poll(() => box.content(note.id), { timeout: 5000 })
    .toBe(`# ${box.prefix} search\n\nbaz bar baz\n\n\`\`\`js\nbaz()\n\`\`\``);
});

// Ultra: the palette lists the occurrences by note, replaces one of them, then all after confirming, the locked
// note left as it is.
test('the Ultra palette replaces a text in every note (#113)', async ({ page }) => {
  const word = `${box.prefix}word`;
  const one = await box.note(`# ${box.prefix}-one\n${word} and ${word}`);
  const two = await box.note(`a ${word}`);
  const locked = await box.note(`${word} locked`);
  await box.api.patch(`/api/notes/${locked.id}`, { data: { readonly: true } });
  try {
    await box.api.patch('/api/me', { data: { plan: 'ultra' } });
    await page.goto('/');
    await expect(page.getByRole('button', { name: /Rechercher/ })).toBeVisible();
    await page.keyboard.press('ControlOrMeta+k');
    await page.getByRole('option', { name: 'Remplacer dans toutes les notes' }).click();
    const dialog = page.getByRole('dialog');
    await dialog.getByRole('textbox', { name: 'Texte à remplacer' }).fill(word);
    await dialog.getByRole('textbox', { name: 'Remplacer par' }).fill('done');
    await expect(dialog).toContainText('3 occurrences dans 2 notes.');
    await expect(dialog).toContainText('Une note verrouillée reste telle quelle.');

    const first = dialog
      .getByRole('listitem')
      .filter({ hasText: `${box.prefix}-one` })
      .first();
    await first.getByRole('button', { name: 'Remplacer cette occurrence' }).first().click();
    await expect(dialog).toContainText('2 occurrences dans 2 notes.');
    expect(await box.content(one.id)).toBe(`# ${box.prefix}-one\ndone and ${word}`);

    await dialog.getByRole('button', { name: 'Tout remplacer' }).click();
    await page.getByRole('dialog').last().getByRole('button', { name: 'Tout remplacer' }).click();
    await expect(page.getByText('2 notes modifiées', { exact: true })).toBeVisible();
    expect(await box.content(one.id)).toBe(`# ${box.prefix}-one\ndone and done`);
    expect(await box.content(two.id)).toBe('a done');
    expect(await box.content(locked.id)).toBe(`${word} locked`);
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

test('a tag picked after a # in the palette becomes a chip of the field, cycled as in the sidebar', async ({
  page,
}) => {
  const tag = box.prefix.replace('-', '');
  await box.note(`# Étiquetée ${box.prefix}\n\n#${tag}`);
  try {
    await page.goto('/');
    await expect(page.getByRole('button', { name: /Rechercher/ })).toBeVisible();
    await page.keyboard.press('ControlOrMeta+k');
    const search = page.getByPlaceholder('Chercher une note, une action…');
    const chip = page.getByRole('dialog').getByRole('button', { name: `#${tag}`, exact: true });
    const note = page.getByRole('option', { name: new RegExp(`^Étiquetée ${box.prefix}`) });
    await search.fill(`#${tag.slice(0, -2)}`);
    await page.getByRole('option', { name: `#${tag}`, exact: true }).click();
    // Picked, the tag leaves the text for a chip, included, and the palette lists the notes carrying it.
    await expect(search).toHaveValue('');
    await expect(chip).toHaveAttribute('aria-pressed', 'true');
    await expect(note).toBeVisible();
    await chip.click();
    await expect(chip).toHaveClass(/line-through/);
    await expect(note).toBeHidden();
    // Backspace in the empty field takes the chip away; picked again, the action opens the tag's page.
    await search.press('Backspace');
    await expect(chip).toBeHidden();
    await search.fill(`#${tag.slice(0, -2)}`);
    await page.getByRole('option', { name: `#${tag}`, exact: true }).click();
    await page.getByRole('option', { name: `Aller à #${tag}` }).click();
    await expect(page).toHaveURL(`/tags/${tag}`);
  } finally {
    await box.api.delete(`/api/tags/${tag}`);
  }
});

test('the tags after a # in the palette scroll to the last, past the first 12', async ({ page }) => {
  const prefix = box.prefix.replace('-', '');
  const values = Array.from({ length: 15 }, (_, index) => `${prefix}t${String(index).padStart(2, '0')}`);
  expect((await box.api.post('/api/tags', { data: { values } })).ok()).toBe(true);
  try {
    await page.goto('/');
    await expect(page.getByRole('button', { name: /Rechercher/ })).toBeVisible();
    await page.keyboard.press('ControlOrMeta+k');
    await page.getByPlaceholder('Chercher une note, une action…').fill(`#${prefix}t`);
    const last = page.getByRole('option', { name: `#${values.at(-1)}`, exact: true });
    await last.scrollIntoViewIfNeeded();
    await expect(last).toBeVisible();
  } finally {
    await box.api.delete('/api/tags', { data: { values } });
  }
});
