import { expect, test } from '@playwright/test';
import { sandbox } from './helpers';

let box: Awaited<ReturnType<typeof sandbox>>;
test.beforeEach(async () => (box = await sandbox()));
test.afterEach(async () => box.dispose());

// The handle between two stacked panels follows the mouse, whichever edge the second note was opened at: Reka reads a
// panel's order once, when it mounts, and a panel opened at the top used to sit last for it.
for (const edge of ['Ouvrir en haut', 'Ouvrir en bas']) {
  test(`the handle follows the mouse after a note opened with "${edge}"`, async ({ page }) => {
    const beside = await box.note(`# Beside ${box.prefix}`);
    const main = await box.note(`# Main ${box.prefix}\n\n[Beside](note:${beside.id})`);
    try {
      await box.api.patch('/api/me', { data: { plan: 'ultra' } });
      await page.setViewportSize({ width: 390, height: 800 });
      await page.goto(`/notes/${main.id}`);
      await page.locator(`[data-note-id="${main.id}"] a[data-wikilink]`).click({ button: 'right' });
      await page.getByRole('menuitem', { name: edge }).click();
      await expect(page.getByRole('region', { name: 'Panneau 2' })).toBeVisible();

      const handle = page.locator('[data-resize-handle]');
      const y = async () => (await handle.boundingBox())!.y;
      await expect.poll(y).toBeGreaterThan(0);
      const from = await y();
      const box_ = (await handle.boundingBox())!;
      await page.mouse.move(box_.x + box_.width / 2, from + box_.height / 2);
      await page.mouse.down();
      await page.mouse.move(box_.x + box_.width / 2, from + box_.height / 2 + 40, { steps: 8 });
      await page.mouse.up();
      expect(await y()).toBeGreaterThan(from + 20);
    } finally {
      await box.api.patch('/api/me', { data: { plan: 'base' } });
    }
  });
}
