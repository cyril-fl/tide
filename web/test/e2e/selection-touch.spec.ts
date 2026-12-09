import { expect, test, type Page } from '@playwright/test';
import { sandbox } from './helpers';

let box: Awaited<ReturnType<typeof sandbox>>;
test.beforeEach(async () => (box = await sandbox()));
test.afterEach(async () => box.dispose());
test.use({ hasTouch: true, isMobile: true, viewport: { width: 390, height: 844 } });

// A finger held down and moved: Playwright's tap is a short press only.
async function finger(page: Page) {
  const cdp = await page.context().newCDPSession(page);
  const touch = (type: 'touchStart' | 'touchMove' | 'touchEnd', x?: number, y?: number) =>
    cdp.send('Input.dispatchTouchEvent', { type, touchPoints: x === undefined ? [] : [{ x, y: y! }] });
  return {
    down: (x: number, y: number) => touch('touchStart', x, y),
    move: (x: number, y: number) => touch('touchMove', x, y),
    up: async () => {
      await touch('touchEnd');
      await cdp.detach();
    },
  };
}

async function centre(page: Page, name: RegExp) {
  const box = (await page.getByRole('main').getByRole('link', { name }).boundingBox())!;
  return [box.x + box.width / 2, box.y + box.height / 2] as const;
}

// The menu at 700 ms, then the selection mode, the row held checked; the finger moving on draws the square (#245).
test('a finger held on a row past its menu enters the selection mode and draws the square', async ({ page }) => {
  for (const title of ['Alpha', 'Bravo', 'Charlie']) await box.note(`# ${title}`);
  await page.goto(`/folders/${box.folder.id}`);
  const main = page.getByRole('main');
  await expect(main.getByRole('link', { name: /Charlie/ })).toBeVisible();
  const links = main.getByRole('link', { name: /Alpha|Bravo|Charlie/ });
  const first = (await links.first().boundingBox())!;
  const last = (await links.last().boundingBox())!;

  const hand = await finger(page);
  // The menu shows only from 700 to 1200 ms, shorter than expect's retries: the next test sees it.
  await hand.down(first.x + first.width / 2, first.y + first.height / 2);
  await expect(main.getByText('1 sélectionné', { exact: true })).toBeVisible();
  await expect(page.getByRole('menu')).toBeHidden();
  await expect(main.locator('[data-check]')).toHaveCount(3);
  for (let y = first.y; y <= last.y + last.height / 2; y += 10) await hand.move(first.x + first.width / 2, y);
  await expect(main.getByText('3 sélectionnés')).toBeVisible();
  await hand.up();

  // A tap checks or unchecks a row, it does not open it; Done leaves the mode.
  await page.touchscreen.tap(...(await centre(page, /Bravo/)));
  await expect(main.getByText('2 sélectionnés')).toBeVisible();
  expect(page.url()).toContain(`/folders/${box.folder.id}`);
  await page.getByRole('button', { name: 'Terminé' }).tap();
  await expect(main.locator('[data-check]')).toHaveCount(0);
  await expect(main.getByText(/sélectionné/)).toBeHidden();
});

// A finger that drew the square ends with no click: the first tap after it, on Done out of the list, still counts.
test('the first tap after a square drawn by a finger leaves the selection mode', async ({ page }) => {
  for (const title of ['Alpha', 'Bravo']) await box.note(`# ${title}`);
  await page.goto(`/folders/${box.folder.id}`);
  const main = page.getByRole('main');
  await expect(main.getByRole('link', { name: /Bravo/ })).toBeVisible();
  const [x, y] = await centre(page, /Alpha/);
  const [, toY] = await centre(page, /Bravo/);

  const hand = await finger(page);
  await hand.down(x, y);
  await expect(main.getByText('1 sélectionné', { exact: true })).toBeVisible();
  for (let at = y; at <= toY; at += 10) await hand.move(x, at);
  await expect(main.getByText('2 sélectionnés')).toBeVisible();
  await hand.up();
  await page.getByRole('button', { name: 'Terminé' }).tap();
  await expect(main.locator('[data-check]')).toHaveCount(0);
});

// In the mode, a drag from the checkboxes adds the rows it touches, the list does not scroll; a long press on a checked
// row opens the menu of the whole selection.
test('in the selection mode, a drag from the checkboxes checks the rows, their menu acts on all', async ({ page }) => {
  for (const title of ['Alpha', 'Bravo', 'Charlie']) await box.note(`# ${title}`);
  await page.goto(`/folders/${box.folder.id}`);
  const main = page.getByRole('main');
  await expect(main.getByRole('link', { name: /Charlie/ })).toBeVisible();
  const links = main.getByRole('link', { name: /Alpha|Bravo|Charlie/ });

  let hand = await finger(page);
  await hand.down(...(await centre(page, /Alpha/)));
  await expect(main.getByText('1 sélectionné', { exact: true })).toBeVisible();
  await hand.up();

  const boxes = main.locator('[data-check]');
  const from = (await boxes.first().boundingBox())!;
  const to = (await boxes.last().boundingBox())!;
  hand = await finger(page);
  await hand.down(from.x + from.width / 2, from.y + from.height / 2);
  for (let y = from.y; y <= to.y + to.height / 2; y += 10) await hand.move(from.x + from.width / 2, y);
  await hand.up();
  await expect(main.getByText('3 sélectionnés')).toBeVisible();
  await expect(links).toHaveCount(3);
  expect(page.url()).toContain(`/folders/${box.folder.id}`);

  hand = await finger(page);
  await hand.down(...(await centre(page, /Bravo/)));
  await expect(page.getByRole('menuitem', { name: 'Déplacer vers…' })).toBeVisible();
  await hand.up();
  await expect(page.getByRole('menuitem', { name: 'Sélectionner' })).toHaveCount(0);
  await page.getByRole('menuitem', { name: 'Supprimer' }).tap();
  await expect(links).toHaveCount(0);
});

// The finger moving on after the menu of a long press drags the row into a folder; in the selection mode, a checked
// row drags the whole selection (#245).
test('a finger moving on past the menu drags the row, a checked one the selection', async ({ page }) => {
  await box.api.post('/api/folders', { data: { title: 'Destination', parent_id: box.folder.id } });
  for (const title of ['Alpha', 'Bravo', 'Charlie']) await box.note(`# ${title}`);
  await page.goto(`/folders/${box.folder.id}`);
  const main = page.getByRole('main');
  await expect(main.getByRole('link', { name: /Charlie/ })).toBeVisible();

  const drag = async (name: RegExp) => {
    const [x, y] = await centre(page, name);
    const [toX, toY] = await centre(page, /Destination/);
    const hand = await finger(page);
    await hand.down(x, y);
    await expect(page.getByRole('menu')).toBeVisible();
    for (let step = 1; step <= 10; step++) await hand.move(x + ((toX - x) * step) / 10, y + ((toY - y) * step) / 10);
    await expect(page.getByRole('menu')).toBeHidden();
    await hand.up();
  };

  await drag(/Alpha/);
  await expect(main.getByRole('link', { name: /Alpha/ })).toBeHidden();
  await expect(page).toHaveURL(new RegExp(box.folder.id)); // Let go, the finger opens nothing.

  // Into the mode on Bravo, Charlie checked by a tap, then Charlie dragged with Bravo.
  const hand = await finger(page);
  await hand.down(...(await centre(page, /Bravo/)));
  await expect(main.getByText('1 sélectionné', { exact: true })).toBeVisible();
  await hand.up();
  await page.touchscreen.tap(...(await centre(page, /Charlie/)));
  await expect(main.getByText('2 sélectionnés')).toBeVisible();
  await drag(/Charlie/);
  await expect(main.getByRole('link', { name: /Bravo|Charlie/ })).toHaveCount(0);
});

// The list does not scroll under a dragging finger: held at the top edge, the finger scrolls it up to the folder (#323).
test('a finger dragging a row to the edge of a long list scrolls it', async ({ page }) => {
  await box.api.post('/api/folders', { data: { title: 'Destination', parent_id: box.folder.id } });
  await box.notes(Array.from({ length: 60 }, (_, i) => `# Row ${String(i).padStart(2, '0')}`));
  await page.goto(`/folders/${box.folder.id}`);
  const main = page.getByRole('main');
  const destination = main.getByRole('link', { name: /Destination/ });
  await expect(destination).toBeVisible();
  const panel = main.locator('[data-slot="body"]').first();
  await panel.evaluate((element) => (element.scrollTop = element.scrollHeight));
  await expect(destination).toBeHidden();

  const [x, y] = await centre(page, /Row 59/);
  const top = (await panel.boundingBox())!.y;
  const hand = await finger(page);
  await hand.down(x, y);
  await expect(page.getByRole('menu')).toBeVisible();
  for (let step = 1; step <= 10; step++) await hand.move(x, y + ((top + 4 - y) * step) / 10);
  await expect(destination).toBeInViewport();
  const [toX, toY] = await centre(page, /Destination/);
  await hand.move(toX, toY);
  await hand.up();
  await expect(main.getByRole('link', { name: /Row 59/ })).toBeHidden();
});
