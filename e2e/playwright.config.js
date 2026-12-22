// End-to-end test: a real hub and agent, a real browser.
//   make e2e                       — the Playwright browser
//   E2E_CHANNEL=chrome make e2e    — the installed Chrome
// Without E2E_DOCKER=1 the part about the container log is skipped: it needs Docker.
import { defineConfig } from '@playwright/test'

export default defineConfig({
  testDir: '.',
  outputDir: '../test-results',
  timeout: 240_000,
  expect: { timeout: 10_000 },
  workers: 1,
  // A retry would hide flakiness: the test has one hub and one history.
  retries: 0,
  forbidOnly: !!process.env.CI,
  reporter: process.env.CI ? [['list'], ['github']] : 'list',
  use: {
    channel: process.env.E2E_CHANNEL || undefined,
    actionTimeout: 10_000,
    locale: 'en-US',
    timezoneId: 'UTC',
    viewport: { width: 1440, height: 900 },
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
  },
})
