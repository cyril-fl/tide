import { execFileSync } from 'node:child_process';
import { expect, test } from '@playwright/test';
import { throwaway } from './helpers';

/** Runs an admin command of the server in the API's container, as the throwaway accounts are made. */
function server(...args: string[]) {
  execFileSync('docker', ['exec', '-i', 'note-api', '/tide-server', ...args]);
}

// An account of its own: the shared e2e account must stay enabled, and this one is deleted with the test.
test('an account disabled on the server is sent back to the login, and comes back once enabled', async ({
  browser,
}) => {
  const account = await throwaway();
  const page = await (await browser.newContext({ storageState: account.storageState })).newPage();
  try {
    await page.goto('/');
    await expect(page.getByRole('button', { name: 'Menu du compte' })).toBeVisible();

    server('user', 'disable', account.name);
    // The session is still in the base, and refused with a 401 the app reads as logged out.
    expect((await account.api.get('/api/me')).status()).toBe(401);
    await page.reload();
    await expect(page).toHaveURL(/\/login/);

    // The right password does not log in either.
    await page.getByLabel('Nom', { exact: true }).fill(account.name);
    await page.getByLabel('Mot de passe', { exact: true }).fill(account.password);
    await page.getByRole('button', { name: /Se connecter/ }).click();
    await expect(page.getByRole('alert')).toBeVisible();
    await expect(page).toHaveURL(/\/login/);

    server('user', 'enable', account.name);
    await page.getByRole('button', { name: /Se connecter/ }).click();
    await expect(page).not.toHaveURL(/\/login/);
    await expect(page.getByRole('button', { name: 'Menu du compte' })).toBeVisible();
  } finally {
    await page.context().close();
    await account.dispose();
  }
});
