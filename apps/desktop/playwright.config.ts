import { defineConfig, devices } from '@playwright/test';

// End-to-end tests of the browser mode: a real Daemon, a real Service behind
// a test gateway and the interface served by Vite (see e2e/harness.ts). They
// run in CI only; without the binaries they are skipped, or fail when
// SYNCSAVE_E2E_REQUIRED=1.
export default defineConfig({
  testDir: './e2e',
  workers: 1,
  fullyParallel: false,
  timeout: 180_000,
  expect: { timeout: 60_000 },
  retries: 0,
  reporter: process.env.CI ? [['list'], ['html', { open: 'never' }]] : 'list',
  use: {
    ...devices['Desktop Chrome'],
    locale: 'fr-FR',
    trace: 'retain-on-failure',
  },
});
