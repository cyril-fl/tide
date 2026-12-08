import { expect, test } from '@playwright/test';
import { sandbox } from './helpers';

let box: Awaited<ReturnType<typeof sandbox>>;
test.beforeEach(async () => (box = await sandbox()));
test.afterEach(async () => box.dispose());

test('a note dragged onto a folder moves into it', async ({ page }) => {
  await box.api.post('/api/folders', { data: { title: 'Destination', parent_id: box.folder.id } });
  await box.note('# Voyageuse');
  await page.goto(`/folders/${box.folder.id}`);
  const main = page.getByRole('main');

  // By its title: the blank of a row starts the lasso (#245).
  await main.getByText('Voyageuse').dragTo(main.getByRole('link', { name: /Destination/ }));
  await expect(main.getByRole('link', { name: /Voyageuse/ })).toBeHidden();
  await main.getByRole('link', { name: /Destination/ }).click();
  await expect(main.getByRole('link', { name: /Voyageuse/ })).toBeVisible();
});

test('a note moved from its right-click menu goes into the folder picked, ⌘Z brings it back', async ({ page }) => {
  await box.api.post('/api/folders', { data: { title: 'Destination', parent_id: box.folder.id } });
  await box.note('# Voyageuse');
  await page.goto(`/folders/${box.folder.id}`);
  const main = page.getByRole('main');

  await main.getByRole('link', { name: /Voyageuse/ }).click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Déplacer vers…' }).click();
  await page.getByPlaceholder('Déplacer vers…').fill('Destination');
  await page.getByRole('option', { name: 'Destination' }).filter({ hasText: box.prefix }).click();
  await expect(main.getByRole('link', { name: /Voyageuse/ })).toBeHidden();
  await expect(page.getByRole('dialog')).toBeHidden();

  await page.keyboard.press('ControlOrMeta+z');
  await expect(main.getByRole('link', { name: /Voyageuse/ })).toBeVisible();
});

test('a removed note comes back from the trash, then leaves it for good', async ({ page }) => {
  const note = await box.note(`# Recyclée ${box.prefix}`);
  await page.goto(`/folders/${box.folder.id}`);
  const main = page.getByRole('main');

  await main.getByRole('link', { name: /Recyclée/ }).click({ button: 'right' });
  // The open menu hides the page from the roles: wait for the removal itself, or the navigation cancels it.
  const removed = page.waitForResponse((response) => response.url().endsWith(`/api/notes/${note.id}`));
  await page.getByRole('menuitem', { name: 'Supprimer' }).click();
  await removed;
  await expect(main.getByRole('link', { name: /Recyclée/ })).toBeHidden();

  await page.goto('/trash');
  const row = main.getByRole('listitem').filter({ hasText: `Recyclée ${box.prefix}` });
  await row.getByRole('button', { name: 'Restaurer' }).click();
  await expect(row).toBeHidden();
  await page.goto(`/folders/${box.folder.id}`);
  await expect(main.getByRole('link', { name: /Recyclée/ })).toBeVisible();

  await box.api.delete(`/api/notes/${note.id}`);
  await page.goto('/trash');
  await row.getByRole('button', { name: 'Supprimer définitivement' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Supprimer' }).click();
  await expect(row).toBeHidden();
  expect((await box.api.post('/api/restore', { data: { ids: [note.id] } })).ok()).toBe(true);
  expect(await (await box.api.get(`/api/notes/${note.id}`)).status()).toBe(404); // Nothing left to restore.
});

// The folder goes to the trash while its new note is open (another device): the note is refused in French, not lost with it (#63).
test('a new note in a trashed folder is refused with a French text', async ({ page }) => {
  await page.goto(`/notes/new?parent=${box.folder.id}`);
  await box.api.delete(`/api/folders/${box.folder.id}`);

  await page.locator('.ProseMirror').click();
  await page.keyboard.type('Perdue ?');
  await expect(page.getByText('Le dossier parent est dans la corbeille').first()).toBeVisible();
  const items = await (await box.api.get(`/api/items?parent=${box.folder.id}`)).json();
  expect(items).toHaveLength(0);
});

// 201 notes: one page more than the web app reads at once (#142).
const pages = Array.from({ length: 201 }, (_, i) => `# Page ${String(i).padStart(3, '0')}`);

// A big folder reads its first page only, then the next one when scrolled to its end (#142).
test('a folder bigger than a page reads its notes as it scrolls', async ({ page }) => {
  await box.notes(pages);
  const reads: string[] = [];
  page.on(
    'request',
    (request) => request.url().includes(`/api/items?parent=${box.folder.id}`) && reads.push(request.url()),
  );
  await page.goto(`/folders/${box.folder.id}`);
  const main = page.getByRole('main');

  await expect(main.getByRole('link', { name: /Page 000/ })).toBeVisible();
  expect(reads).toEqual([expect.stringContaining('limit=200&offset=0')]);
  await main.hover();
  await page.mouse.wheel(0, 100_000);
  await expect(main.getByRole('link', { name: /Page 200/ })).toBeVisible();
  expect(reads).toHaveLength(2);
});

// Opening a note then coming back puts the folder's list where it was scrolled, not back at its top.
test('a folder keeps its scroll when coming back from a note', async ({ page }) => {
  await box.notes(pages.slice(0, 80));
  await page.goto(`/folders/${box.folder.id}`);
  const main = page.getByRole('main');
  await expect(main.getByRole('link', { name: /Page 000/ })).toBeVisible();
  await main.hover();
  await page.mouse.wheel(0, 100_000);
  const last = main.getByRole('link', { name: /Page 079/ });
  await expect(last).toBeInViewport();

  await last.click();
  await expect(page).toHaveURL(/\/notes\//);
  await page.goBack();
  await expect(main.getByRole('link', { name: /Page 079/ })).toBeInViewport();
  await expect(main.getByRole('link', { name: /Page 000/ })).not.toBeInViewport();
});

// A tag and a search with a page more than the web app reads at once render only the rows in sight (#143).
for (const [name, path, api] of [
  ['the page of a tag', (tag: string) => `/tags/${tag}`, (tag: string) => `/api/tags/${tag}?`],
  ['a search', (tag: string) => `/search?q=${tag}`, (tag: string) => `/api/search?q=${tag}&`],
] as const)
  test(`${name} bigger than a page reads its notes as it scrolls`, async ({ page }) => {
    const tag = box.prefix;
    const notes = pages.map((content) => `${content}\n\n#${tag}`);
    // A search ranks the latest edited first (#170): Page 200 is made first and Page 000 last, alone.
    await box.note(notes[200]!);
    await box.notes(notes.slice(1, 200));
    await box.note(notes[0]!);
    try {
      const reads: string[] = [];
      page.on('request', (request) => request.url().includes(api(tag)) && reads.push(request.url()));
      await page.goto(path(tag));
      const main = page.getByRole('main');

      await expect(main.getByRole('link', { name: /Page 000/ })).toBeVisible();
      expect(reads).toEqual([expect.stringContaining('limit=200&offset=0')]);
      expect(await main.getByRole('link').count()).toBeLessThan(100);
      await main.hover();
      await page.mouse.wheel(0, 100_000);
      await expect(main.getByRole('link', { name: /Page 200/ })).toBeVisible();
      expect(reads).toHaveLength(2);
    } finally {
      await box.api.delete(`/api/tags/${tag}`);
    }
  });

// The shell the search, a tag and a smart folder share (ItemsPage): their empty states, actions and selection.
test('the search, a tag and a smart folder list their notes or say why they are empty', async ({ page }) => {
  const tag = box.prefix.replace('-', '');
  await box.note(`# Trouvée ${box.prefix}`);
  expect((await box.api.post('/api/tags', { data: { values: [tag] } })).ok()).toBe(true);
  const main = page.getByRole('main');
  const shows = async (path: string, text: string) => {
    await page.goto(path);
    await expect(main.getByText(text, { exact: true })).toBeVisible();
  };
  try {
    await box.api.patch('/api/me', {
      data: {
        plan: 'pro',
        saved_searches: [
          { id: 'full', name: 'Pleine', text: box.prefix },
          { id: 'void', name: 'Vide', text: 'zzqqxx' },
        ],
      },
    });
    await shows('/search', 'Rechercher dans les notes');
    await shows('/search?q=zzqqxx', 'Aucun résultat');
    await shows(`/tags/${tag}`, 'Aucune note avec ce tag');
    await expect(main.getByRole('link', { name: 'Nouvelle note avec ces tags' })).toBeVisible();
    await shows('/tags/zzqqxx', "Ce tag n'existe pas");
    await shows('/searches/void', 'Aucune note ne correspond');
    await shows('/searches/none', "Ce dossier intelligent n'existe pas");

    await page.goto('/searches/full');
    await expect(main.getByRole('button', { name: 'Éditer', exact: true })).toBeVisible();
    await expect(main.getByRole('button', { name: 'Supprimer', exact: true })).toBeVisible();
    await main.getByRole('link', { name: /Trouvée/ }).click({ modifiers: ['ControlOrMeta'] });
    await expect(main.getByText('1 sélectionné')).toBeVisible();
    await expect(main.getByRole('button', { name: 'Éditer', exact: true })).toBeHidden(); // The bar replaces them.
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base', saved_searches: [] } });
    await box.api.delete(`/api/tags/${tag}`);
  }
});

// The chips of the smart folder dialog (ChipPicker): a tag cycles through three states, a folder through two,
// a folder is picked by its name over its parent's path and two of the same name show their parent.
test('a smart folder saves the tag and folder chips as clicked', async ({ page }) => {
  const tag = box.prefix.replace('-', '');
  expect((await box.api.post('/api/tags', { data: { values: [tag] } })).ok()).toBe(true);
  for (const parent of ['A', 'B']) {
    const folder = await (
      await box.api.post('/api/folders', { data: { title: parent, parent_id: box.folder.id } })
    ).json();
    await box.api.post('/api/folders', { data: { title: 'Jumeau', parent_id: folder.id } });
  }
  try {
    await box.api.patch('/api/me', {
      data: { plan: 'pro', saved_searches: [{ id: 'chips', name: 'Puces', text: box.prefix }] },
    });
    await page.goto('/searches/chips');
    await page.getByRole('main').getByRole('button', { name: 'Éditer', exact: true }).click();
    const dialog = page.getByRole('dialog');
    // The placeholder and the name reach the menu through ChipPicker's $attrs.
    const menu = async (criterion: string, placeholder: string) => {
      await dialog.getByRole('button', { name: 'Ajouter un critère' }).click();
      await page.getByRole('menuitem', { name: criterion, exact: true }).click();
      const input = dialog.getByRole('combobox', { name: criterion, exact: true });
      await expect(input).toHaveAttribute('placeholder', placeholder);
      await input.click();
    };

    await menu('Tags', 'Choisir des tags…');
    await page.getByRole('option', { name: `#${tag}`, exact: true }).click();
    await page.keyboard.press('Escape');
    await dialog.getByRole('button', { name: `Doit avoir #${tag} : cliquer pour l'un des tags` }).click();
    await dialog.getByRole('button', { name: `L'un des tags, #${tag} : cliquer pour l'exclure` }).click();
    await expect(dialog.getByRole('button', { name: `Sans #${tag} : cliquer pour l'exiger` })).toBeVisible();

    await menu('Dossiers', 'Choisir des dossiers…');
    await page.getByRole('option', { name: box.prefix, exact: true }).click();
    await page
      .getByRole('option', { name: 'Jumeau' })
      .filter({ hasText: `${box.prefix} / A` })
      .click();
    await page
      .getByRole('option', { name: 'Jumeau' })
      .filter({ hasText: `${box.prefix} / B` })
      .click();
    await page.keyboard.press('Escape');
    await dialog.getByRole('button', { name: `Dans /${box.prefix} : cliquer pour l'exclure` }).click();
    await expect(dialog.getByRole('button', { name: `Hors de /${box.prefix} : cliquer pour l'inclure` })).toHaveText(
      box.prefix,
    );
    for (const parent of ['A', 'B'])
      await expect(dialog.getByRole('button', { name: `Dans /${box.prefix}/${parent}/Jumeau :` })).toHaveText(
        `${parent} / Jumeau`,
      );

    const saved = page.waitForResponse((r) => r.url().includes('/api/me') && r.request().method() === 'PATCH');
    await dialog.getByRole('button', { name: 'Enregistrer' }).click();
    const search = (await (await saved).json()).saved_searches[0];
    expect(search.no_tag_ids).toHaveLength(1);
    expect(search.no_folder_ids).toEqual([box.folder.id]);
    expect(search.folder_ids).toHaveLength(2);
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base', saved_searches: [] } });
    await box.api.delete(`/api/tags/${tag}`);
  }
});

// The tree learns from has_folders that a folder opens, and reads only folders, never the notes of a big one (#140).
test('the sidebar tree opens a folder without reading its notes', async ({ page }) => {
  const branch = await (
    await box.api.post('/api/folders', { data: { title: 'Branche', parent_id: box.folder.id } })
  ).json();
  await box.api.post('/api/folders', { data: { title: 'Feuille', parent_id: branch.id } });
  await box.note('# Cachée');
  const reads: string[] = [];
  page.on('request', (request) => request.url().includes('/api/items') && reads.push(request.url()));

  await page.goto('/');
  const tree = page.getByRole('navigation');
  const row = tree.getByRole('listitem').filter({ has: page.getByRole('link', { name: box.prefix, exact: true }) });
  await row.getByRole('button', { name: 'Déplier' }).first().click();
  const branchRow = row.getByRole('listitem').filter({ hasText: 'Branche' });
  await branchRow.getByRole('button', { name: 'Déplier' }).click();
  await expect(branchRow.getByRole('link', { name: 'Feuille' })).toBeVisible();
  await expect(branchRow.getByRole('listitem').filter({ hasText: 'Feuille' }).getByRole('button')).toHaveCount(0);
  await expect(row.getByText('Cachée')).toHaveCount(0); // The recent notes above may show it, the tree not.
  expect(reads.filter((url) => !url.includes('kind=folder') && url.includes(box.folder.id))).toEqual([]);
});

// Every row asks for the account (through usePlan): the app reads it once, not once per row (#156).
test('opening a folder reads the account once', async ({ page }) => {
  await box.notes(Array.from({ length: 40 }, (_, i) => `# Ligne ${i}`));
  const reads = { me: 0, folders: 0, recent: 0 };
  page.on('request', (request) => {
    const path = new URL(request.url()).pathname.replace('/api/', '');
    if (path in reads) reads[path as keyof typeof reads]++;
  });
  await page.goto(`/folders/${box.folder.id}`);

  await expect(page.getByRole('main').getByRole('link', { name: /Ligne/ }).first()).toBeVisible();
  await page.waitForLoadState('networkidle');
  expect(reads).toEqual({ me: 1, folders: 1, recent: 1 });
});

// Neutral: pinned first, then by name; then choices added in turn, kept on the account for the other devices.
test('a folder sorts by several choices, back to neutral', async ({ page }) => {
  const older = await box.note('# Ancienne');
  await box.note('# Brouillon');
  const pinned = await box.note('# Zénith');
  await box.api.patch(`/api/notes/${pinned.id}`, { data: { pinned: true } });
  await box.api.patch(`/api/notes/${older.id}`, { data: { content: '# Ancienne\n\nretouchée' } });
  await box.api.patch('/api/me', { data: { sort: '' } });
  await page.goto(`/folders/${box.folder.id}`);
  // Not by role: the open menu hides the page from the roles. ul: the breadcrumb's crumbs are li of an ol.
  const titles = page.locator('main ul > li');
  const saved = () => expect.poll(async () => (await (await box.api.get('/api/me')).json()).sort);

  try {
    await expect(titles).toHaveText([/Zénith/, /Ancienne/, /Brouillon/]);
    // A choice goes ascending, then descending, then off; the menu stays open between clicks.
    await page.getByRole('button', { name: 'Trier par', exact: true }).click();
    await page.getByRole('menuitem', { name: 'Épinglés' }).click();
    await expect(titles).toHaveText([/Zénith/, /Ancienne/, /Brouillon/]);
    const modified = page.getByRole('menuitem', { name: 'Date de modification' });
    await modified.click();
    await expect(titles).toHaveText([/Zénith/, /Brouillon/, /Ancienne/]); // pinned, then the oldest edit
    await modified.click();
    await expect(titles).toHaveText([/Zénith/, /Ancienne/, /Brouillon/]);
    await saved().toBe('pinned,-updated');
    await page.getByRole('menuitem', { name: 'Épinglés en premier' }).click();
    await page.getByRole('menuitem', { name: 'Épinglés en dernier' }).click();
    await saved().toBe('-updated');
    await expect(titles).toHaveText([/Ancienne/, /Zénith/, /Brouillon/]); // a sort without pinned leaves them in place
    await page.getByRole('menuitem', { name: 'Réinitialiser' }).click();
    await expect(titles).toHaveText([/Zénith/, /Ancienne/, /Brouillon/]);
    await saved().toBe('');
  } finally {
    await box.api.patch('/api/me', { data: { sort: '' } });
  }
});

// The list's headers sort both ways, and the menu's Type keeps notes, then folders only.
test('the list headers sort and the menu filters by kind', async ({ page }) => {
  await box.api.post('/api/folders', { data: { title: 'Classeur', parent_id: box.folder.id } });
  await box.note('# Alpha');
  await box.note('# Bêta');
  await box.api.patch('/api/me', { data: { sort: '' } });
  await page.goto(`/folders/${box.folder.id}`);
  const titles = page.locator('main ul > li');

  try {
    await expect(titles).toHaveText([/Classeur/, /Alpha/, /Bêta/]);
    const byName = page.getByRole('button', { name: 'Trier par Nom' });
    await byName.click();
    await byName.click(); // ascending, then descending; folders stay first
    await expect(titles).toHaveText([/Classeur/, /Bêta/, /Alpha/]);
    await expect.poll(async () => (await (await box.api.get('/api/me')).json()).sort).toBe('-title');

    // The Type row goes to the next type at each click, the menu open.
    await page.getByRole('button', { name: 'Trier par', exact: true }).click();
    const type = page.getByRole('menuitem', { name: /^Type/ });
    await type.click();
    await expect(titles).toHaveText([/Bêta/, /Alpha/]);
    await type.click();
    await expect(titles).toHaveText([/Classeur/]);
  } finally {
    await box.api.patch('/api/me', { data: { sort: '' } });
  }
});

test.describe('copy', () => {
  test.use({ permissions: ['clipboard-read', 'clipboard-write'] });

  // The path and the wiki link are hidden from the menu (useItemCopy.ts): the id stays, what a script or an agent names it by.
  test("a note's right-click menu copies its id, and no longer offers its path", async ({ page }) => {
    const note = await box.note('# Chemin');
    await page.goto(`/folders/${box.folder.id}`);

    await page
      .getByRole('main')
      .getByRole('link', { name: /Chemin/ })
      .click({ button: 'right' });
    await page.getByRole('menuitem', { name: 'Copier' }).click();
    await expect(page.getByRole('menuitem', { name: 'Le chemin' })).toBeHidden();
    await page.getByRole('menuitem', { name: "L'ID" }).click();
    // The id is read before it is written: wait for the clipboard itself.
    await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toBe(note.id);
  });
});

test("a folder's empty space has its own menu, a row keeps the item's", async ({ page }) => {
  await box.note('# Rangée');
  await page.goto(`/folders/${box.folder.id}`);
  const main = page.getByRole('main');

  await main.getByRole('link', { name: /Rangée/ }).click({ button: 'right' });
  await expect(page.getByRole('menuitem', { name: 'Épingler' })).toBeVisible();
  await expect(page.getByRole('menuitem', { name: 'Trier par' })).toBeHidden();
  await page.keyboard.press('Escape');

  await main.click({ button: 'right', position: { x: 20, y: 300 } });
  await page.getByRole('menuitem', { name: 'Trier par' }).click();
  await expect(page.getByRole('menuitem', { name: 'Nom' })).toBeVisible();
  await expect(page.getByRole('menuitem', { name: 'Épingler' })).toBeHidden();
});

test('a right click while the menu is open moves it, never to the browser', async ({ page }) => {
  await box.note('# Rangée');
  await page.goto(`/folders/${box.folder.id}`);
  const main = page.getByRole('main');

  await main.getByRole('link', { name: /Rangée/ }).click({ button: 'right' });
  await expect(page.getByRole('menuitem', { name: 'Épingler' })).toBeVisible();

  // The menu is not modal: modal kept the body on pointer-events none while open, so the next right click
  // missed the panel and the browser showed its own menu, every other one.
  await main.click({ button: 'right', position: { x: 20, y: 300 } });
  await expect(page.getByRole('menuitem', { name: 'Trier par' })).toBeVisible();
});

test('a click beside the open menu closes it, never opens the row under it', async ({ page }) => {
  await box.note('# Alpha');
  await box.note('# Beta');
  await page.goto(`/folders/${box.folder.id}`);
  const main = page.getByRole('main');
  const beta = (await main.getByRole('link', { name: /Beta/ }).boundingBox())!;

  await main.getByRole('link', { name: /Alpha/ }).click({ button: 'right' });
  await expect(page.getByRole('menuitem', { name: 'Épingler' })).toBeVisible();

  // The menu is not modal, so this click would reach Beta's link without useMenuDismiss.
  await page.mouse.click(beta.x + beta.width - 10, beta.y + beta.height / 2);
  await expect(page.getByRole('menuitem', { name: 'Épingler' })).toBeHidden();
  await expect(page).toHaveURL(`/folders/${box.folder.id}`);
});

test("a long press on a row opens the item's menu, not the folder's on top of it", async ({ page }) => {
  await box.note('# Pressée');
  await page.goto(`/folders/${box.folder.id}`);
  const row = page.getByRole('main').getByRole('link', { name: /Pressée/ });

  await row.dispatchEvent('pointerdown', { pointerType: 'touch', isPrimary: true, bubbles: true });
  await expect(page.getByRole('menuitem', { name: 'Épingler' })).toBeVisible();
  await expect(page.getByRole('menuitem', { name: 'Trier par' })).toBeHidden();
});

test.describe('on a touch screen', () => {
  test.use({ hasTouch: true, isMobile: true, viewport: { width: 390, height: 844 } });

  test('the finger lifted after a long press keeps the menu, never opens the row', async ({ page }) => {
    await box.note('# Pressée');
    await page.goto(`/folders/${box.folder.id}`);
    const row = (await page
      .getByRole('main')
      .getByRole('link', { name: /Pressée/ })
      .boundingBox())!;
    const point = { x: row.x + row.width / 2, y: row.y + row.height / 2 };
    const cdp = await page.context().newCDPSession(page);
    const touch = (type: string, touchPoints: object[]) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints });

    await touch('touchStart', [point]);
    await expect(page.getByRole('menuitem', { name: 'Épingler' })).toBeVisible();
    // The menu is not modal: the click a release sends opened the note, and its mousedown's focus closed the menu.
    await touch('touchEnd', []);
    const move = (await page.getByRole('menuitem', { name: 'Déplacer vers' }).boundingBox())!;
    await touch('touchStart', [{ x: move.x + move.width / 2, y: move.y + move.height / 2 }]);
    await touch('touchEnd', []);
    await expect(page.getByRole('dialog')).toBeVisible();
    await expect(page).toHaveURL(`/folders/${box.folder.id}`);
  });

  test('a tap beside the open menu closes it, never opens the row under it', async ({ page }) => {
    await box.note('# Alpha');
    await box.note('# Beta');
    await page.goto(`/folders/${box.folder.id}`);
    const main = page.getByRole('main');
    const alpha = (await main.getByRole('link', { name: /Alpha/ }).boundingBox())!;
    const beta = (await main.getByRole('link', { name: /Beta/ }).boundingBox())!;
    const cdp = await page.context().newCDPSession(page);
    const touch = (type: string, touchPoints: object[]) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints });

    await touch('touchStart', [{ x: alpha.x + 20, y: alpha.y + alpha.height / 2 }]);
    await expect(page.getByRole('menuitem', { name: 'Épingler' })).toBeVisible();
    await touch('touchEnd', []);
    // The menu is not modal: without useMenuDismiss this tap's click would open Beta.
    await page.touchscreen.tap(beta.x + beta.width - 10, beta.y + beta.height / 2);
    await expect(page.getByRole('menuitem', { name: 'Épingler' })).toBeHidden();
    await expect(page).toHaveURL(`/folders/${box.folder.id}`);
  });

  test('a long press elsewhere while the menu is open opens it there', async ({ page }) => {
    await box.note('# Pressée');
    await page.goto(`/folders/${box.folder.id}`);
    const row = (await page
      .getByRole('main')
      .getByRole('link', { name: /Pressée/ })
      .boundingBox())!;
    const cdp = await page.context().newCDPSession(page);
    const touch = (type: string, touchPoints: object[]) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints });
    const menu = page.getByRole('menu');

    await touch('touchStart', [{ x: row.x + 20, y: row.y + 10 }]);
    await expect(page.getByRole('menuitem', { name: 'Épingler' })).toBeVisible();
    await touch('touchEnd', []);
    await touch('touchStart', [{ x: 300, y: 750 }]);
    await expect(page.getByRole('menuitem', { name: 'Trier par' })).toBeVisible();
    await touch('touchEnd', []);
    // Moved rather than opened again, the menu stayed where the previous press had put it.
    const before = (await menu.boundingBox())!;
    await touch('touchStart', [{ x: 50, y: 600 }]);
    await expect.poll(async () => (await menu.boundingBox())?.x).toBeLessThan(before.x);
    await touch('touchEnd', []);
  });
});
