// Screenshots a page of the running app as the e2e account, its settings changed for the shot, then set back.
// node scripts/screenshot.mjs <out.png> [page path] [settings JSON for PATCH /api/me]
// e.g. node scripts/screenshot.mjs /tmp/nord-dark.png /settings '{"theme":"nord","color_mode":"dark"}'
// Needs `make up` and the account E2E_NAME (e2e by default, password E2E_PASSWORD or e2e-password):
// tide-server user add e2e. The e2e runs no longer use it, each makes its own.
import { chromium, request } from '@playwright/test';

const APP = process.env.E2E_APP ?? 'http://localhost:3000';
const API = process.env.E2E_API ?? 'http://localhost:8080';

const [out, path = '/', settings = '{}'] = process.argv.slice(2);
if (!out) {
  console.error('usage: node scripts/screenshot.mjs <out.png> [page path] [settings JSON]');
  process.exit(2);
}
const changes = JSON.parse(settings);

const api = await request.newContext({ baseURL: API, extraHTTPHeaders: { Origin: APP } });
const login = await api.post('/api/login', {
  data: { name: process.env.E2E_NAME ?? 'e2e', password: process.env.E2E_PASSWORD ?? 'e2e-password' },
});
if (!login.ok()) throw new Error(`login: ${login.status()} ${await login.text()}: tide-server user add e2e`);
const before = await (await api.get('/api/me')).json();
const browser = await chromium.launch({ channel: 'chrome' });
try {
  if (Object.keys(changes).length) {
    const edit = await api.patch('/api/me', { data: changes });
    if (!edit.ok()) throw new Error(`PATCH /api/me: ${edit.status()} ${await edit.text()}`);
  }
  const page = await browser.newPage({
    storageState: await api.storageState(),
    locale: 'fr-FR',
    viewport: { width: Number(process.env.E2E_WIDTH ?? 1100), height: 800 },
  });
  await page.goto(APP + path);
  await page.waitForLoadState('networkidle');
  await page.waitForTimeout(500); // the theme and mode of the account apply once /api/me answered
  // E2E_CLICK: the accessible name of a button to click before the shot (a dialog, a menu).
  if (process.env.E2E_CLICK) {
    await page.getByRole('button', { name: process.env.E2E_CLICK }).first().click();
    await page.waitForTimeout(500); // the dialog's opening transition
  }
  await page.screenshot({ path: out });
  console.log(out);
} finally {
  // Only the keys changed go back: the account is a real one, kept between shots. The plan last, on its own: a plan
  // without skills refuses them in the same edit, which would keep the shot's plan.
  const { plan, ...rest } = changes;
  const restore = (keys) => api.patch('/api/me', { data: Object.fromEntries(keys.map((key) => [key, before[key]])) });
  if (Object.keys(rest).length) await restore(Object.keys(rest));
  if (plan !== undefined) await restore(['plan']);
  await browser.close();
}
