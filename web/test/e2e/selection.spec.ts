import { expect, test } from '@playwright/test';
import { sandbox } from './helpers';

let box: Awaited<ReturnType<typeof sandbox>>;
test.beforeEach(async () => (box = await sandbox()));
test.afterEach(async () => box.dispose());

// The range spans the two pages read, the first one out of sight by then (#142).
test('a ⇧-click range spans the pages read', async ({ page }) => {
  await box.notes(Array.from({ length: 201 }, (_, i) => `# Page ${String(i).padStart(3, '0')}`));
  await page.goto(`/folders/${box.folder.id}`);
  const main = page.getByRole('main');

  await main.getByRole('link', { name: /Page 000/ }).click({ modifiers: ['ControlOrMeta'] });
  await main.hover();
  await page.mouse.wheel(0, 100_000);
  await main.getByRole('link', { name: /Page 200/ }).click({ modifiers: ['Shift'] });
  await expect(main.getByText('201 sélectionnés')).toBeVisible();
});

// The middle page is never in sight: the ⇧-click range and the square read it before selecting (#324).
test('a ⇧-click range and a square select the items of the pages not read yet', async ({ page }) => {
  await box.notes(Array.from({ length: 601 }, (_, i) => `# Page ${String(i).padStart(3, '0')}`));
  await page.goto(`/folders/${box.folder.id}`);
  const main = page.getByRole('main');

  await main.getByRole('link', { name: /Page 000/ }).click({ modifiers: ['ControlOrMeta'] });
  await main.hover();
  await page.mouse.wheel(0, 100_000);
  await main.getByRole('link', { name: /Page 600/ }).click({ modifiers: ['Shift'] });
  await expect(main.getByText('601 sélectionnés')).toBeVisible();

  await page.reload();
  await main.hover();
  await page.mouse.wheel(0, 100_000);
  const last = main.getByRole('link', { name: /Page 600/ });
  await expect(last).toBeVisible();
  const end = (await last.boundingBox())!;
  await page.mouse.move(end.x + 20, end.y + end.height + 8);
  await page.mouse.down();
  await page.mouse.move(end.x + 20, end.y - 100, { steps: 5 });
  await page.mouse.wheel(0, -100_000);
  const first = main.getByRole('link', { name: /Page 000/ });
  await expect(first).toBeVisible();
  const start = (await first.boundingBox())!;
  await page.mouse.move(end.x + 20, start.y + 4, { steps: 5 });
  await page.mouse.up();
  await expect(main.getByText('601 sélectionnés')).toBeVisible();
});

// The actions on several items are in the context menu of one of them.
test('several items are selected, moved, then removed together', async ({ page }) => {
  const sub = await (
    await box.api.post('/api/folders', { data: { title: 'Rangement', parent_id: box.folder.id } })
  ).json();
  await box.note('# Alpha');
  await box.note('# Bravo');
  await page.goto(`/folders/${box.folder.id}`);
  const main = page.getByRole('main');

  await main.getByRole('link', { name: /Alpha/ }).click({ modifiers: ['ControlOrMeta'] });
  await main.getByRole('link', { name: /Bravo/ }).click({ modifiers: ['ControlOrMeta'] });
  await expect(main.getByText('2 sélectionnés')).toBeVisible();
  await expect(page).toHaveURL(new RegExp(box.folder.id)); // ⌘-click selects, it does not open.

  await main.getByRole('link', { name: /Bravo/ }).click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Déplacer vers…' }).click();
  await page.getByPlaceholder('Déplacer vers…').fill('Rangement');
  // The move's answer, not the row gone: the open palette hides the page from the roles, and leaving cuts the request.
  const moved = page.waitForResponse((response) => response.url().endsWith('/api/move') && response.ok());
  await page.getByRole('option', { name: 'Rangement' }).filter({ hasText: box.prefix }).click();
  await moved;
  await expect(main.getByRole('link', { name: /Alpha/ })).toBeHidden();

  await page.goto(`/folders/${sub.id}`);
  await main.getByRole('link', { name: /Alpha/ }).click({ modifiers: ['ControlOrMeta'] });
  await main.getByRole('link', { name: /Bravo/ }).click({ modifiers: ['Shift'] });
  await main.getByRole('link', { name: /Bravo/ }).click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Supprimer' }).click();
  await expect(main.getByText('Ce dossier est vide')).toBeVisible();
});

// Any selection, by the mouse as by a finger, is one mode: the checkboxes, the bar in place of the page's actions.
test('⌘A selects every item, again unselects them, the bar in place of the page actions', async ({ page }) => {
  await box.note('# Alpha');
  await box.note('# Bravo');
  await page.goto(`/folders/${box.folder.id}`);
  const main = page.getByRole('main');
  await expect(main.getByRole('link', { name: /Bravo/ })).toBeVisible();

  await page.keyboard.press('ControlOrMeta+a');
  await expect(main.getByText('2 sélectionnés')).toBeVisible();
  await expect(main.locator('footer').getByText('2 sélectionnés')).toHaveCount(0);
  await expect(main.locator('[data-check]')).toHaveCount(2);
  await page.keyboard.press('ControlOrMeta+a');
  await expect(main.getByText('2 sélectionnés')).toBeHidden();
  await expect(main.locator('[data-check]')).toHaveCount(0);

  // A plain click checks instead of opening; the bar edits its tags; Done leaves.
  await page.keyboard.press('ControlOrMeta+a');
  await main.getByRole('link', { name: /Alpha/ }).click();
  await expect(main.getByText('1 sélectionné', { exact: true })).toBeVisible();
  await expect(page).toHaveURL(new RegExp(box.folder.id));
  await expect(main.getByRole('button', { name: 'Modifier les tags' })).toBeEnabled();
  await main.getByRole('button', { name: 'Terminé' }).click();
  await expect(main.getByText(/sélectionné/)).toBeHidden();
});

test('⌘Z takes back a move and a deletion, ⌘Y does them again', async ({ page }) => {
  await box.api.post('/api/folders', { data: { title: 'Rangement', parent_id: box.folder.id } });
  await box.note('# Alpha');
  await page.goto(`/folders/${box.folder.id}`);
  const main = page.getByRole('main');
  const alpha = main.getByRole('link', { name: /Alpha/ });

  await alpha.click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Déplacer vers…' }).click();
  await page.getByPlaceholder('Déplacer vers…').fill('Rangement');
  await page.getByRole('option', { name: 'Rangement' }).filter({ hasText: box.prefix }).click();
  await expect(alpha).toBeHidden();
  await page.keyboard.press('ControlOrMeta+z');
  await expect(alpha).toBeVisible();
  await page.keyboard.press('ControlOrMeta+y');
  await expect(alpha).toBeHidden();
  await page.keyboard.press('ControlOrMeta+z');
  await expect(alpha).toBeVisible();

  await alpha.click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Supprimer' }).click();
  await expect(alpha).toBeHidden();
  await page.keyboard.press('ControlOrMeta+z');
  await expect(alpha).toBeVisible();
});

// A tag's list selects and moves like a folder's; ⌘Z sends each note back to its own folder.
test('notes of a tag from two folders are moved, ⌘Z puts each one back', async ({ page }) => {
  const tag = box.prefix.replace('-', '');
  const folder = async (title: string) =>
    (await (await box.api.post('/api/folders', { data: { title, parent_id: box.folder.id } })).json()) as {
      id: string;
    };
  const other = await folder('Autre');
  const into = await folder('Rangement');
  const alpha = await box.note(`# Alpha\n\n#${tag}`);
  const bravo = (await (
    await box.api.post('/api/notes', { data: { content: `# Bravo\n\n#${tag}`, parent_id: other.id } })
  ).json()) as { id: string };
  const parent = async (id: string) =>
    ((await (await box.api.get(`/api/notes/${id}`)).json()) as { item: { parent_id?: string } }).item.parent_id;
  try {
    await page.goto(`/tags/${tag}`);
    const main = page.getByRole('main');
    await main.getByRole('link', { name: /Alpha/ }).click({ modifiers: ['ControlOrMeta'] });
    await main.getByRole('link', { name: /Bravo/ }).click({ modifiers: ['ControlOrMeta'] });
    await expect(main.getByText('2 sélectionnés')).toBeVisible();
    await expect(page).toHaveURL(`/tags/${tag}`);

    await main.getByRole('link', { name: /Alpha/ }).click({ button: 'right' });
    await page.getByRole('menuitem', { name: 'Déplacer vers…' }).click();
    await page.getByPlaceholder('Déplacer vers…').fill('Rangement');
    await page.getByRole('option', { name: 'Rangement' }).filter({ hasText: box.prefix }).click();
    await expect.poll(() => parent(bravo.id)).toBe(into.id);
    expect(await parent(alpha.id)).toBe(into.id);

    await page.keyboard.press('ControlOrMeta+z');
    await expect.poll(() => parent(bravo.id)).toBe(other.id);
    expect(await parent(alpha.id)).toBe(box.folder.id);
  } finally {
    await box.api.delete(`/api/tags/${tag}`);
  }
});

test('dragging a square over the empty space selects the rows it touches', async ({ page }) => {
  await box.notes(['# Alpha', '# Bravo', '# Charlie']);
  await page.goto(`/folders/${box.folder.id}`);
  const main = page.getByRole('main');
  const alpha = (await main.getByRole('link', { name: /Alpha/ }).boundingBox())!;
  const bravo = (await main.getByRole('link', { name: /Bravo/ }).boundingBox())!;
  const charlie = (await main.getByRole('link', { name: /Charlie/ }).boundingBox())!;
  await expect(main.getByRole('link', { name: /Charlie/ })).toBeVisible();

  // From the empty space under the last row, up to the middle of the second.
  await page.mouse.move(alpha.x + 20, charlie.y + charlie.height + 20);
  await page.mouse.down();
  await page.mouse.move(alpha.x + 20, bravo.y + bravo.height / 2, { steps: 5 });
  await page.mouse.up();
  await expect(main.getByText('2 sélectionnés')).toBeVisible();
  await expect(page).toHaveURL(new RegExp(box.folder.id));
});

// A list row is as wide as the list: the blank between its title and its date starts a square too (#245), without
// dragging the row nor opening it.
test('a square dragged from the blank part of a row selects the rows it touches', async ({ page }) => {
  await box.notes(['# Alpha', '# Bravo', '# Charlie']);
  await page.goto(`/folders/${box.folder.id}`);
  const main = page.getByRole('main');
  await expect(main.getByRole('link', { name: /Charlie/ })).toBeVisible();
  const alpha = (await main.getByRole('link', { name: /Alpha/ }).boundingBox())!;
  const charlie = (await main.getByRole('link', { name: /Charlie/ }).boundingBox())!;

  await page.mouse.move(charlie.x + charlie.width / 2, charlie.y + charlie.height / 2);
  await page.mouse.down();
  await page.mouse.move(alpha.x + alpha.width / 2, alpha.y + alpha.height / 2, { steps: 5 });
  await page.mouse.up();
  await expect(main.getByText('3 sélectionnés')).toBeVisible();
  await expect(page).toHaveURL(new RegExp(box.folder.id));
});

// The square starts where the content was: scrolled while dragging, it grows over the rows that come, and the rows
// gone out of the virtual list stay selected.
test('a square dragged while the list scrolls keeps the rows gone out of sight', async ({ page }) => {
  await box.notes(Array.from({ length: 120 }, (_, i) => `# Row ${String(i).padStart(3, '0')}`));
  await page.goto(`/folders/${box.folder.id}`);
  const main = page.getByRole('main');
  const count = async () => Number((await main.getByText(/\d+ sélectionnés/).textContent())!.match(/\d+/)![0]);
  await main.hover();
  await page.mouse.wheel(0, 100_000);
  const last = main.getByRole('link', { name: /Row 119/ });
  await expect(last).toBeVisible();
  const box119 = (await last.boundingBox())!;

  await page.mouse.move(box119.x + 20, box119.y + box119.height + 8);
  await page.mouse.down();
  await page.mouse.move(box119.x + 20, box119.y - 150, { steps: 5 });
  await expect(main.getByText(/\d+ sélectionnés/)).toBeVisible();
  const before = await count();
  await page.mouse.wheel(0, -1500);
  await expect.poll(count).toBeGreaterThan(before + 30);
  await page.mouse.up();
  await expect(page).toHaveURL(new RegExp(box.folder.id));
});

// The blank part of a selected row drags the selection, it does not start a square.
test('several selected rows dragged from the blank part of one move together', async ({ page }) => {
  await box.api.post('/api/folders', { data: { title: 'Destination', parent_id: box.folder.id } });
  await box.note('# Alpha');
  await box.note('# Bravo');
  await page.goto(`/folders/${box.folder.id}`);
  const main = page.getByRole('main');
  await main.getByRole('link', { name: /Alpha/ }).click({ modifiers: ['ControlOrMeta'] });
  await main.getByRole('link', { name: /Bravo/ }).click({ modifiers: ['ControlOrMeta'] });
  await expect(main.getByText('2 sélectionnés')).toBeVisible();

  await main
    .getByRole('link', { name: /Bravo/ })
    .dragTo(main.getByRole('link', { name: /Destination/ }), { sourcePosition: { x: 250, y: 10 } });
  await expect(main.getByRole('link', { name: /Alpha/ })).toBeHidden();
  await expect(main.getByRole('link', { name: /Bravo/ })).toBeHidden();
});

// The selection's Tags… edits only the tags its notes share: each note keeps its own.
test('the tags common to the selected notes are added and removed, each note keeps its own', async ({ page }) => {
  const tag = (name: string) => `${box.prefix.replace('-', '')}${name}`;
  const alpha = await box.note(`# Alpha\n\n#${tag('common')} #${tag('own')}`);
  const bravo = await box.note(`# Bravo\n\n#${tag('common')}`);
  const tagsOf = async () =>
    (await (await box.api.post('/api/notes/tags', { data: { ids: [alpha.id, bravo.id] } })).json()) as Record<
      string,
      string[]
    >;
  try {
    await page.goto(`/folders/${box.folder.id}`);
    const main = page.getByRole('main');
    await main.getByRole('link', { name: /Alpha/ }).click({ modifiers: ['ControlOrMeta'] });
    await main.getByRole('link', { name: /Bravo/ }).click();
    await main.getByRole('button', { name: 'Modifier les tags' }).click();

    const dialog = page.getByRole('dialog', { name: 'Modifier les tags' });
    await expect(dialog.getByRole('button', { name: `Retirer #${tag('common')}` })).toBeVisible();
    await expect(dialog.getByText(`#${tag('own')}`)).toHaveCount(0);
    await dialog.getByRole('button', { name: `Retirer #${tag('common')}` }).click();
    await expect(dialog.getByText("Ces notes n'ont aucun tag en commun.")).toBeVisible();
    await dialog.getByRole('combobox', { name: 'Ajouter des tags…' }).fill(tag('added'));
    await page.getByRole('option', { name: new RegExp(tag('added')) }).click();
    await expect(dialog.getByRole('button', { name: `Retirer #${tag('added')}` })).toBeVisible();
    await dialog.getByRole('heading').click(); // Closes the menu, which may cover the actions.
    await dialog.getByRole('button', { name: 'Enregistrer' }).click();
    await expect(dialog).toBeHidden();

    expect(await tagsOf()).toEqual({ [alpha.id]: [tag('added'), tag('own')], [bravo.id]: [tag('added')] });
  } finally {
    for (const name of ['common', 'own', 'added']) await box.api.delete(`/api/tags/${tag(name)}`);
  }
});
