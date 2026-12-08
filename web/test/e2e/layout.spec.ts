import { expect, test } from '@playwright/test';
import { sandbox } from './helpers';

let box: Awaited<ReturnType<typeof sandbox>>;
test.beforeEach(async () => (box = await sandbox()));
test.afterEach(async () => box.dispose());

test('the sidebar collapses to a rail of icons and comes back', async ({ page }) => {
  await box.note('# Récente'); // The section shows with a note only.
  await page.goto('/');
  const tree = page.getByRole('navigation').getByText('Récentes');
  await expect(tree).toBeVisible();
  await page.getByRole('button', { name: 'Replier la barre latérale' }).first().click();
  await expect(tree).toBeHidden();
  // Still there, reduced: search and the pages stay one click away.
  await page.getByRole('navigation').getByRole('button', { name: 'Rechercher' }).click();
  await expect(page.getByRole('dialog')).toBeVisible();
  await page.keyboard.press('Escape');
  await page.getByRole('button', { name: 'Déployer la barre latérale' }).click();
  await expect(tree).toBeVisible();
});

test('the rail links the pages and lights the one shown', async ({ page }) => {
  await box.api.patch('/api/me', { data: { plan: 'pro' } }); // The graph and new note buttons are Pro.
  try {
    await page.goto('/');
    await page.getByRole('button', { name: 'Replier la barre latérale' }).first().click();
    const rail = page.getByRole('navigation', { name: 'Navigation' });
    const [notes, graph, newNote] = ['Notes', 'Graphe', 'Nouvelle note'].map((name) =>
      rail.getByRole('link', { name, exact: true }),
    );
    const lit = /(^| )bg-elevated( |$)/;
    await expect(notes).toHaveClass(lit);
    await expect(graph).not.toHaveClass(lit);
    await graph.click();
    await expect(page).toHaveURL(/\/graph$/);
    await expect(graph).toHaveClass(lit);
    await expect(notes).not.toHaveClass(lit);
    await newNote.click();
    await expect(page).toHaveURL(/\/notes\/new/);
    // On a page under the root, Notes is not lit.
    await expect(notes).not.toHaveClass(lit);
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

test('on the Pro settings the rail links their sections', async ({ page }) => {
  await box.api.patch('/api/me', { data: { plan: 'pro' } });
  try {
    await page.goto('/settings/general');
    await page.getByRole('button', { name: 'Replier la barre latérale' }).first().click();
    const rail = page.getByRole('navigation', { name: 'Navigation' });
    const link = (name: string) => rail.getByRole('link', { name, exact: true });
    const lit = /(^| )bg-elevated( |$)/;
    await expect(link('Général')).toHaveClass(lit);
    // The settings' sections take the place of the notes' pages.
    await expect(link('Notes')).toHaveCount(0);
    await expect(link('Nouvelle note')).toHaveCount(0);
    await link('Apparence').click();
    await expect(page).toHaveURL(/\/settings\/appearance$/);
    await expect(link('Apparence')).toHaveClass(lit);
    await expect(link('Général')).not.toHaveClass(lit);
    await link('Compte').click();
    await expect(page).toHaveURL(/\/account$/);
    await expect(link('Compte')).toHaveClass(lit);
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

test('a tag is renamed from its menu in the sidebar', async ({ page }) => {
  const tag = box.prefix.replace('-', '');
  await box.note(`# Taguée\n\n#${tag}`);
  await page.goto('/');
  await page.getByRole('link', { name: `#${tag}` }).click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Renommer' }).click();
  await page.getByRole('dialog').getByRole('textbox').fill(`${tag}x`);
  await page.getByRole('dialog').getByRole('button', { name: 'Renommer' }).click();
  await expect(page.getByRole('link', { name: `#${tag}x` })).toBeVisible();
  await box.api.delete(`/api/tags/${tag}x`); // Trashing the note leaves its tag.
});

test('a folder is made a favorite from its menu', async ({ page }) => {
  await page.goto('/');
  await page.getByRole('navigation').getByText(box.prefix).click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Ajouter aux favoris' }).click();
  await expect(page.getByRole('navigation').getByRole('link', { name: box.prefix })).toHaveCount(2); // In the tree and in the favorites.
  await expect(page.getByRole('navigation').getByText('Favoris')).toBeVisible();
});

test('on a phone the sidebar opens as a drawer', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 800 });
  await page.goto('/');
  await page.getByRole('button', { name: 'Ouvrir la barre latérale' }).click();
  await expect(page.getByRole('dialog').getByRole('button', { name: /Rechercher/ })).toBeVisible();
});

// The drawer hides the page from screen readers: the editor must not keep the focus behind it (#302).
test('on a phone the drawer takes the focus from the editor', async ({ page }) => {
  const note = await box.note('# Focalisée\n\nTexte');
  await page.setViewportSize({ width: 390, height: 800 });
  await page.goto(`/notes/${note.id}`);
  const editor = page.locator('.ProseMirror');
  await editor.click();
  await expect(editor).toBeFocused();
  // Chrome's "Blocked aria-hidden" warning never reaches Playwright's console events: its cause is watched instead.
  await page.evaluate(() => {
    const blocked: string[] = ((window as unknown as { blocked: string[] }).blocked = []);
    new MutationObserver((records) => {
      for (const { target } of records)
        if ((target as Element).getAttribute('aria-hidden') === 'true' && target.contains(document.activeElement))
          blocked.push(document.activeElement!.outerHTML.slice(0, 80));
    }).observe(document.body, { attributes: true, attributeFilter: ['aria-hidden'], subtree: true });
  });
  await page.getByRole('button', { name: 'Ouvrir la barre latérale' }).click();
  const drawer = page.getByRole('dialog');
  await expect(drawer.getByRole('button', { name: /Rechercher/ })).toBeVisible();
  await expect.poll(() => drawer.evaluate((el) => el.contains(document.activeElement))).toBe(true);
  expect(await page.evaluate(() => (window as unknown as { blocked: string[] }).blocked)).toEqual([]);
});

// Several tags are picked in a row: the drawer stays open on a tag page.
test('on a phone the drawer stays open while tags are picked', async ({ page }) => {
  const tag = box.prefix.replace('-', '');
  await box.note(`# Taguée\n\n#${tag}`);
  await page.setViewportSize({ width: 390, height: 800 });
  await page.goto('/');
  await page.getByRole('button', { name: 'Ouvrir la barre latérale' }).click();
  const link = page.getByRole('dialog').getByRole('link', { name: `#${tag}` });
  await link.click();
  await expect(page).toHaveURL(new RegExp(`/tags/${tag}$`));
  await expect(link).toHaveAttribute('aria-pressed', 'true'); // Still in the open drawer, the tag lit.
  await box.api.delete(`/api/tags/${tag}`); // Trashing the note leaves its tag.
});

test('a second folder of the same name is refused', async ({ page }) => {
  await box.api.post('/api/folders', { data: { title: 'Doublon', parent_id: box.folder.id } });
  await page.goto(`/folders/${box.folder.id}`);
  await page.getByRole('main').getByRole('button', { name: 'Nouveau dossier' }).click();
  await page.getByRole('dialog').getByRole('textbox').fill('doublon');
  await page.getByRole('dialog').getByRole('button', { name: 'Enregistrer' }).click();
  await expect(page.getByText('Un dossier porte déjà ce nom à cet endroit.', { exact: true })).toBeVisible();
});

test('each sidebar section lists its own items, the open notes from two on', async ({ page }) => {
  const other = await box.note(`# Autre ${box.prefix}`);
  const kept = await box.note(`# Gardée ${box.prefix}`);
  await box.api.patch(`/api/notes/${kept.id}`, { data: { pinned: true } });
  await box.api.patch(`/api/notes/${kept.id}`, { data: { readonly: true } });
  const first = await box.note(`# Première ${box.prefix}\n\n[Autre](note:${other.id}) #${box.prefix}`);
  await box.api.patch(`/api/folders/${box.folder.id}`, { data: { pinned: true } });
  const section = (name: string) => page.locator('section', { has: page.getByRole('heading', { name, exact: true }) });
  try {
    const search = { id: crypto.randomUUID(), name: `Smart ${box.prefix}` };
    await box.api.patch('/api/me', { data: { plan: 'ultra', saved_searches: [search] } });
    await page.goto(`/notes/${first.id}`);

    const favorites = section('Favoris');
    await expect(favorites.getByRole('link', { name: box.prefix })).toHaveAttribute(
      'href',
      `/folders/${box.folder.id}`,
    );
    const pinned = section('Épinglées');
    await expect(pinned.getByRole('link', { name: `Gardée ${box.prefix}` })).toBeVisible();
    await expect(pinned.getByLabel('Verrouillée')).toBeVisible();
    const recent = section('Récentes');
    await expect(recent.getByRole('link', { name: `Première ${box.prefix}` })).toBeVisible();
    await expect(recent.getByRole('link', { name: `Gardée ${box.prefix}` })).toHaveCount(0);
    await expect(section('Dossiers intelligents').getByText(search.name)).toBeVisible();
    await expect(section('Tags').getByRole('link', { name: `#${box.prefix}` })).toBeVisible();

    // One note open: Récentes lists it already.
    const link = page.locator(`[data-note-id="${first.id}"] a[data-wikilink]`);
    await expect(link).toBeVisible();
    await expect(section('Ouvertes')).toHaveCount(0);
    await link.click({ button: 'right' });
    await page.getByRole('menuitem', { name: 'Ouvrir dans un nouvel onglet' }).click();
    await expect(section('Ouvertes').getByRole('link')).toHaveText([`Première ${box.prefix}`, `Autre ${box.prefix}`]);

    await pinned.getByRole('button', { name: 'Désépingler' }).click();
    await expect(pinned).toHaveCount(0);
    await favorites.getByRole('button', { name: 'Retirer des favoris' }).click();
    await expect(favorites).toHaveCount(0);
  } finally {
    // Two edits: the smart folders are refused to the base plan, which would leave the account on ultra.
    await box.api.patch('/api/me', { data: { saved_searches: [] } });
    await box.api.patch('/api/me', { data: { plan: 'base' } });
    await box.api.delete(`/api/tags/${box.prefix}`);
  }
});

test('a note dropped on Notes in the sidebar leaves its folder', async ({ page }) => {
  const note = await box.note(`# Sortante ${box.prefix}`);
  try {
    await page.goto(`/folders/${box.folder.id}`);
    const row = page.getByRole('main').getByText(`Sortante ${box.prefix}`);
    const moved = page.waitForResponse((response) => response.request().method() !== 'GET' && response.ok());
    await row.dragTo(
      page.getByRole('navigation', { name: 'Navigation' }).getByRole('link', { name: 'Notes', exact: true }),
    );
    await moved;
    await expect(row).toHaveCount(0);
  } finally {
    // At the root now, out of the folder the sandbox deletes.
    await box.api.delete(`/api/notes/${note.id}`);
    await box.api.delete(`/api/trash/${note.id}`);
  }
});
