import { expect, request, test } from '@playwright/test';
import { API, APP, SESSION } from '../../playwright.config';

test('the device page lets the CLI in with the code tide login shows', async ({ page }) => {
  const api = await request.newContext({ baseURL: API, extraHTTPHeaders: { Origin: APP }, storageState: SESSION });
  const login = await (await api.post('/api/device/code', { data: { name: 'CLI – e2e' } })).json();
  let tokenId = '';
  try {
    // A wrong code is told inline, the page stays.
    await page.goto('/device?code=ZZZZ-ZZZZ');
    await page.getByRole('button', { name: 'Autoriser' }).click();
    await expect(page.getByRole('alert')).toHaveText('Code inconnu, expiré ou déjà utilisé.');

    await page.getByLabel('Code affiché dans le terminal').fill(login.user_code.toLowerCase());
    await page.getByRole('button', { name: 'Autoriser' }).click();
    await expect(page.getByRole('status')).toContainText('Vous pouvez revenir à votre terminal.');

    const token = await api.post('/api/device/token', { data: { device_code: login.device_code } });
    expect(token.status()).toBe(200);
    tokenId = (await token.json()).api_token.id;
  } finally {
    if (tokenId) await api.delete(`/api/me/tokens/${tokenId}`);
    await api.dispose();
  }
});
