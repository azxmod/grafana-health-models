import './tests/grafanaEnv';
import type { PluginOptions } from '@grafana/plugin-e2e';
import { defineConfig, devices } from '@playwright/test';
import baseConfig from './.config/playwright.config';

/**
 * Read environment variables from file.
 * https://github.com/motdotla/dotenv
 */
// require('dotenv').config();

/**
 * See https://playwright.dev/docs/test-configuration.
 */
export default defineConfig<PluginOptions>(baseConfig, {
  // A file runs in one worker, each worker is its own Grafana user (tests/fixtures.ts), and the files that change what
  // others read take a lock (sharedState), so the others run beside them. PW_WORKERS sets the count.
  fullyParallel: false,
  workers: Number(process.env.PW_WORKERS || (process.env.CI ? 2 : 4)),
  // CI prints each test with its time (the dot reporter hides where the minutes go); the HTML report is for the artifact
  ...(process.env.CI ? { reporter: [['list'], ['html', { open: 'never' }]] as const } : {}),
  // A CI runner can take more than the default 5 s to start Grafana's frontend in a new browser context (some 300
  // requests, none cached)
  ...(process.env.CI ? { timeout: 60_000, expect: { timeout: 15_000 } } : {}),
  projects: [
    ...(baseConfig.projects ?? []).map((p) =>
      // The specs start after the app and the custom models are ready (tests/ready.setup.ts)
      p.name === 'chromium' ? { ...p, dependencies: [...(p.dependencies ?? []), 'ready'] } : p
    ),
    {
      name: 'ready',
      testMatch: /ready\.setup\.ts/,
      use: { ...devices['Desktop Chrome'], storageState: 'playwright/.auth/admin.json' },
      dependencies: ['auth'],
    },
  ],
});
