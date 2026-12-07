import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { defineConfig } from '@playwright/test';

export const APP = process.env.E2E_APP ?? 'http://localhost:3000';
export const API = process.env.E2E_API ?? 'http://localhost:8080';
// One id per run, set once in the main process so its workers read the same: two runs at once share nothing.
const RUN = (process.env.E2E_RUN ??= String(process.pid));
// The session of the run's account, written by test/e2e/login.ts: every page and API call starts logged in.
export const SESSION = join(tmpdir(), `tide-e2e-${RUN}.json`);
// Emptied by Playwright at start: a dir of its own, so a concurrent run's files survive. Failures print their paths.
const OUTPUT = join(tmpdir(), `tide-e2e-${RUN}`);

// Runs against the stack started by `make up` (app on :3000, API on :8080), in the installed Chrome:
// no browser to download. E2E_APP and E2E_API point it elsewhere.
export default defineConfig({
  testDir: 'test/e2e',
  globalSetup: './test/e2e/login.ts',
  outputDir: OUTPUT,
  fullyParallel: false,
  workers: 1,
  // Twice Playwright's defaults: the suite grows with the features, and a loaded machine (agents, a stack per branch)
  // made sound tests time out.
  timeout: 60_000,
  expect: { timeout: 10_000 },
  use: {
    baseURL: APP,
    channel: 'chrome',
    colorScheme: 'light',
    // Without the cookie of a language, the app follows the browser's: the tests read French.
    locale: 'fr-FR',
    storageState: SESSION,
    // The service worker of a production build would answer the requests page.route waits for: offline.spec.ts allows it.
    serviceWorkers: 'block',
  },
});
