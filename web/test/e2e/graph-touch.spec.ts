import { expect, test } from '@playwright/test';
import { sandbox } from './helpers';

let box: Awaited<ReturnType<typeof sandbox>>;
test.beforeEach(async () => (box = await sandbox()));
test.afterEach(async () => box.dispose());
test.use({ hasTouch: true, isMobile: true, viewport: { width: 390, height: 844 } });

// A finger hovers nothing: a long press on a square shows its card and lines without opening it, a tap on the
// background hides them.
test('a long press on a square of the graph shows it on a touch screen', async ({ page }) => {
  const tag = box.prefix.replace('-', '');
  const one = await box.note(`# Un ${box.prefix}\n\n#${tag}`);
  await box.note(`# Deux ${box.prefix}\n\n#${tag}`);
  await page.goto(`/graph?note=${one.id}`);
  await expect(page.locator('[data-settled]')).toHaveCount(1);
  const main = page.getByRole('main');
  const square = (await main.getByRole('link', { name: `Deux ${box.prefix}` }).boundingBox())!;
  const [x, y] = [square.x + square.width / 2, square.y + square.height / 2];
  const title = main.getByText(`Deux ${box.prefix}`, { exact: true });
  await expect(title).toHaveCount(0);

  // A finger held on the square: Playwright's tap is a short press only.
  const cdp = await page.context().newCDPSession(page);
  await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x, y }] });
  await expect(title.first()).toBeVisible();
  await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
  await cdp.detach();

  // A tap on the background, the far side of the view from the square, hides it; the press opened nothing meanwhile.
  const view = (await page.locator('[data-settled]').boundingBox())!;
  await page.touchscreen.tap(
    x < view.x + view.width / 2 ? view.x + view.width - 30 : view.x + 30,
    view.y + view.height / 2,
  );
  await expect(title).toHaveCount(0);
  expect(page.url()).toContain(`/graph?note=${one.id}`);
  await box.api.delete(`/api/tags/${tag}`); // Deleting the notes leaves their tag.
});
