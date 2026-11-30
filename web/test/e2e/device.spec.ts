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

    // A pasted code fills the eight boxes: dash dropped, letters in capitals.
    await page
      .getByRole('textbox')
      .first()
      .evaluate((box, text) => {
        const data = new DataTransfer();
        data.setData('text', text);
        box.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }));
      }, login.user_code.toLowerCase());
    await expect(page.getByRole('textbox').last()).toHaveValue(login.user_code.slice(-1));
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
