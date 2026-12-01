import { rm } from 'node:fs/promises';
import { SESSION } from '../../playwright.config';
import { dropStrayAccounts, throwaway } from './helpers';

/**
 * Gives the run an account of its own, logged in once before the tests, then deleted with its data afterwards: two runs
 * at once (agents sharing the stack) never see each other's plan or settings. E2E_NAME and E2E_PASSWORD carry it to
 * the workers. The accounts of killed runs go first; their session files stay in the tmp dir.
 */
export default async function login() {
  dropStrayAccounts();

  const account = await throwaway();
  process.env.E2E_NAME = account.name;
  process.env.E2E_PASSWORD = account.password;
  await account.api.storageState({ path: SESSION });

  return async () => {
    await account.dispose();
    await rm(SESSION, { force: true });
  };
}
