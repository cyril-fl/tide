import { expect, test } from '@playwright/test';
import { sandbox } from './helpers';

let box: Awaited<ReturnType<typeof sandbox>>;
test.beforeEach(async () => (box = await sandbox()));
test.afterEach(async () => box.dispose());

test('a page whose API call never answers leaves its loading state and tells the network is slow', async ({ page }) => {
  // Two tries of API_TIMEOUT and the delay between them, before the page can show anything.
  test.setTimeout(60_000);
  await page.route(`**/api/folders/${box.folder.id}`, () => {}); // Never answered: a train's network.
  await page.goto(`/folders/${box.folder.id}`);
  await expect(page.getByText('Ce dossier est introuvable')).toBeVisible({ timeout: 30_000 });
  await expect(page.getByRole('status').filter({ hasText: 'Réseau lent' })).toBeVisible();
});

test('offline, a failed call shows the offline badge instead of a toast', async ({ page, context }) => {
  await page.goto('/');
  const folder = page.getByRole('navigation').getByText(box.prefix);
  await expect(folder).toBeVisible();
  // In the toasts only: a toast's text is also copied outside, for screen readers.
  const down = page.getByRole('region', { name: 'Notifications' }).getByText("L'API ne répond pas.");

  await context.setOffline(true);
  await expect(page.getByRole('status').filter({ hasText: 'Hors ligne' })).toBeVisible();
  const failed = page.waitForEvent('requestfailed', (request) =>
    request.url().includes(`/api/folders/${box.folder.id}`),
  );
  await folder.click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Ajouter aux favoris' }).click();
  await failed;

  // Online, the same failure toasts: one toast only, the offline one never came.
  await context.setOffline(false);
  await expect(page.getByRole('status')).toBeHidden();
  await page.route(`**/api/folders/${box.folder.id}`, (route) => route.abort());
  await folder.click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Ajouter aux favoris' }).click();
  await expect(down).toHaveCount(1);
});
