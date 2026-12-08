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
