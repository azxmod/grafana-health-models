import { test, expect, pinTenants as tenants, sharedState } from './fixtures';
import pluginJson from '../src/plugin.json';

// Changes what other specs read (the names of tenants): runs alone among the files that do (see sharedState)
sharedState();

// The Tenants tab and the Tenant filter (docs/contributing/design/state-layout.md, the tenant kind). A tenant is where a model lives:
// the models' Tenant column (modelStatus) names it. These specs use the custom models only, so the tenants the models
// have are set here, in the answers the page reads: one tenant for all of them, or two.
const resources = `/api/plugins/${pluginJson.id}/resources`;
const admin = `Basic ${Buffer.from('admin:admin').toString('base64')}`;

// The names that were there before a test are put back after it; the ones the test made are removed
let before: Record<string, string> = {};
const asAdmin = async (playwright: import('@playwright/test').PlaywrightWorkerArgs['playwright'], baseURL?: string) =>
  playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: admin } });

test.beforeEach(async ({ playwright, baseURL }) => {
  const api = await asAdmin(playwright, baseURL);
  try {
    const now = await (await api.get(`${resources}/tenants`)).json();
    before = Object.fromEntries(Object.entries<{ name: string }>(now.tenants ?? {}).map(([k, t]) => [k, t.name]));
  } finally {
    await api.dispose();
  }
});

test.afterEach(async ({ playwright, baseURL }) => {
  const api = await asAdmin(playwright, baseURL);
  try {
    const now = await (await api.get(`${resources}/tenants`)).json();
    for (const [key, t] of Object.entries<{ rev: number; name: string }>(now.tenants ?? {})) {
      const name = before[key] ?? '';
      if (name !== t.name) {
        await api.put(`${resources}/tenants?key=${encodeURIComponent(key)}&rev=${t.rev}`, { data: { name } });
      }
    }
  } finally {
    await api.dispose();
  }
});

test('Settings, Tenants: Default is a row and can be renamed; a stale save is refused with who changed it', async ({
  gotoPage,
  page,
}) => {
  await tenants(page, () => 'default');
  await gotoPage('/settings?tab=tenants');
  const row = page.getByTestId('tenant-row').filter({ hasText: 'default' });
  await expect(row).toHaveCount(1);
  await row.getByRole('button', { name: /^Rename/ }).click();
  await page.getByRole('textbox', { name: /^Name of/ }).fill('Shop');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(row.getByTestId('tenant-name')).toContainText('Shop');
  // The last change reads like the other lists: what and who
  await expect(row).toContainText('named Shop by admin');
  await page.reload();
  await expect(page.getByTestId('tenant-row').filter({ hasText: 'Shop' })).toHaveCount(1);

  // A save from before the first one is refused, with the current names
  const stale = await page.request.put(`${resources}/tenants?key=default&rev=0`, { data: { name: 'Stale' } });
  expect(stale.status()).toBe(409);
  const body = await stale.json();
  expect(body.message).toContain('was changed by');
  expect(body.conflict.current.tenants.default.name).toBe('Shop');
});

test('The Tenant filter and labels show only with two or more tenants, and filter on the key', async ({
  gotoPage,
  page,
}) => {
  await page.setViewportSize({ width: 1600, height: 900 });
  const tenant = page.getByRole('combobox', { name: 'Tenant', exact: true });
  const names = page.getByTestId('row-name');

  // One tenant (Default counts): nothing about tenants
  await tenants(page, () => 'default');
  await gotoPage('/models');
  await expect(names.first()).toBeVisible();
  await expect(tenant).toHaveCount(0);

  // Two: one model is in another tenant
  await page.unrouteAll({ behavior: 'ignoreErrors' });
  await tenants(page, (model) => (model === 'testdata-states' ? 'aws-prod' : 'default'));
  await gotoPage('/models');
  await expect(tenant).toBeVisible();
  const all = await names.count();
  expect(all).toBeGreaterThan(1);
  // Tenant is the first filter of the row
  const team = page.getByRole('combobox', { name: 'Team', exact: true });
  expect((await tenant.boundingBox())!.x).toBeLessThan((await team.boundingBox())!.x);
  // A row says its tenant after the owner
  await expect(page.getByTestId('model-row').filter({ hasText: 'testdata-states' })).toContainText('aws-prod');
  // The model page says it as a badge in its title row, after the owner
  await page.getByTestId('model-row').filter({ hasText: 'testdata-states' }).click();
  await expect(page.getByTestId('model-page-owner')).toBeVisible();
  await expect(page.getByTestId('tenant-badge')).toContainText('aws-prod');
  await page.goBack();
  await tenant.click();
  await page.getByRole('option', { name: 'aws-prod', exact: true }).click();
  await expect(names).toHaveCount(1);
  // One value for all pages: the Commitments page and Maintenance have it too
  await gotoPage('');
  await expect(tenant).toHaveValue('aws-prod');
  await gotoPage('/maintenance');
  await expect(tenant).toHaveValue('aws-prod');
  await page.getByRole('button', { name: 'Clear filters' }).click();
  await expect(tenant).toHaveValue('');
});
