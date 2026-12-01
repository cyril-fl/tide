import { expect, test } from '@playwright/test';
import { SESSION } from '../../playwright.config';
import { sandbox } from './helpers';

let box: Awaited<ReturnType<typeof sandbox>>;
test.beforeEach(async () => (box = await sandbox()));
test.afterEach(async () => box.dispose());

// Zoom spreads the notes from the center: dezoomed, two linked notes come closer, and Recentrer puts them back.
// Dezoomed, not zoomed: the server lays the notes out to the edges, zoomed one leaves the view and loses its link.
// The neighborhood of a note, not every note: on a full account the titles thin out and a note is a bare dot, without link.
test('the graph zooms and recenters', async ({ page }) => {
  const tag = box.prefix.replace('-', '');
  const note = await box.note(`# Un ${box.prefix}\n\n#${tag}`);
  await box.note(`# Deux ${box.prefix}\n\n#${tag}`);
  await page.goto(`/graph?note=${note.id}`);
  await expect(page.locator('[data-settled]')).toHaveCount(1); // The layout moves the notes until then.
  const one = page.getByRole('main').getByRole('link', { name: `Un ${box.prefix}` });
  const two = page.getByRole('main').getByRole('link', { name: `Deux ${box.prefix}` });
  const gap = async () => {
    const [a, b] = [await one.boundingBox(), await two.boundingBox()];
    return Math.hypot(a!.x - b!.x, a!.y - b!.y);
  };

  const before = await gap();
  await page.getByRole('button', { name: 'Dézoomer' }).click();
  expect(await gap()).toBeLessThan(before / 1.3);
  await page.getByRole('button', { name: 'Recentrer' }).click();
  expect(Math.abs((await gap()) - before)).toBeLessThan(1);
  await box.api.delete(`/api/tags/${tag}`); // Deleting the notes leaves their tag.
});

// From a note, the graph is its neighborhood, as the mini graph; Tout le graphe shows every note.
test('the graph of a note shows its neighbors, then every note', async ({ page }) => {
  const tag = box.prefix.replace('-', '');
  const one = await box.note(`# Un ${box.prefix}\n\n#${tag}`);
  await box.note(`# Deux ${box.prefix}\n\n#${tag}`);
  await box.note(`# Seule ${box.prefix}`);
  const main = page.getByRole('main');

  await page.goto(`/graph?note=${one.id}`);
  await expect(page.locator('[data-settled]')).toHaveCount(1);
  await expect(main.getByRole('link', { name: `Deux ${box.prefix}` })).toBeVisible();
  await expect(main.getByRole('link', { name: `Seule ${box.prefix}` })).toHaveCount(0);

  await main.getByRole('link', { name: 'Tout le graphe' }).click();
  await expect(page.locator('[data-settled]')).toHaveCount(1);
  await expect(main.getByRole('link', { name: `Seule ${box.prefix}` })).toBeVisible();
  await box.api.delete(`/api/tags/${tag}`);
});

// The server keeps the layout (#153): another device, with nothing in its browser, gets the same map.
test('another device gets the same layout of the graph', async ({ page, browser }) => {
  const tag = box.prefix.replace('-', '');
  await box.note(`# Un ${box.prefix}\n\n#${tag}`);
  await box.note(`# Deux ${box.prefix}\n\n#${tag}`);
  const place = async (on: typeof page) => {
    await on.goto('/graph');
    await expect(on.locator('[data-settled]')).toHaveCount(1);
    return on
      .getByRole('main')
      .getByRole('link', { name: `Un ${box.prefix}` })
      .boundingBox();
  };

  const here = await place(page);
  const device = await browser.newContext({ storageState: SESSION, locale: 'fr-FR' });
  try {
    expect(await place(await device.newPage())).toEqual(here);
  } finally {
    await device.close();
  }
  await box.api.delete(`/api/tags/${tag}`);
});

// The tag labels: at rest, all the main ones in Ultra with graph_tags; otherwise only the open note's (its square is
// selected), none on the whole graph.
test('the graph shows every tag label only in Ultra', async ({ page }) => {
  const before = await (await box.api.get('/api/me')).json();
  const tag = box.prefix.replace('-', '');
  const one = await box.note(`# Un ${box.prefix}\n\n#${tag}`);
  const main = page.getByRole('main');
  const labels = main.locator('[data-tag]');
  try {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
    await page.goto('/graph');
    await expect(page.locator('[data-settled]')).toHaveCount(1);
    await expect(main.getByRole('link', { name: `Un ${box.prefix}` })).toBeAttached();
    await expect(labels).toHaveCount(0);
    await page.goto(`/graph?note=${one.id}`);
    await expect(main.getByRole('link', { name: `#${tag}` })).toBeVisible();

    await box.api.patch('/api/me', { data: { plan: 'ultra', graph_tags: true } });
    await page.goto('/graph');
    await expect(labels.first()).toBeVisible();

    await box.api.patch('/api/me', { data: { graph_tags: false } });
    await page.reload();
    await expect(page.locator('[data-settled]')).toHaveCount(1);
    await expect(main.getByRole('link', { name: `Un ${box.prefix}` })).toBeAttached();
    await expect(labels).toHaveCount(0);
  } finally {
    await box.api.patch('/api/me', { data: { plan: before.plan, graph_tags: before.graph_tags } });
    await box.api.delete(`/api/tags/${tag}`);
  }
});
