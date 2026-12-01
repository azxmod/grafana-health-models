import type { Page } from '@playwright/test';

import { test, expect, openFilters, pinTenants } from './fixtures';

// The filters of a list: every one is a URL parameter, so a link carries it (the URL wins over the saved Team choice,
// which applies only when the URL has none), changing one replaces the URL, and "Clear filters", the last button of the
// row, is always there and disabled while every filter of the row is at its default

const clear = (page: Pick<Page, 'getByRole'>) => page.getByRole('button', { name: 'Clear filters' });
const team = (page: Page) => page.getByRole('combobox', { name: 'Team', exact: true });

async function pick(page: Page, filter: string, option: string) {
  await page.getByRole('combobox', { name: filter, exact: true }).click();
  await page.getByRole('option', { name: option, exact: true }).click();
}

const lists = [
  { name: 'Overview', path: '' },
  { name: 'Models, All', path: '/models' },
  { name: 'Models, Favorites', path: '/models?tab=favorites' },
  { name: 'Alerts, Firing', path: '/alerts' },
  { name: 'Alerts, History', path: '/alerts?tab=history' },
  { name: 'Maintenance, Scheduled', path: '/maintenance' },
  { name: 'Maintenance, Past', path: '/maintenance?tab=past' },
];

for (const l of lists) {
  test(`${l.name}: Clear filters is disabled at the defaults, and a filter is in the URL until it is cleared`, async ({
    gotoPage,
    page,
  }) => {
    // Wide enough for the row not to wrap (the Alerts filters are the most, with the Tenant filter when there are two tenants)
    await page.setViewportSize({ width: 1900, height: 1000 });
    await gotoPage(l.path);
    await expect(team(page)).toBeVisible();
    await expect(clear(page)).toBeDisabled();
    // The button is the last of the row, at the right of the filters: nothing shifts when it enables
    const before = await team(page).boundingBox();
    const button = await clear(page).boundingBox();
    expect(button!.x).toBeGreaterThan(before!.x);
    await pick(page, 'Team', 'No owner');
    await expect(page).toHaveURL(/team=none/);
    await expect(clear(page)).toBeEnabled();
    expect(Math.abs((await team(page).boundingBox())!.x - before!.x)).toBeLessThanOrEqual(1);
    expect(Math.abs((await clear(page).boundingBox())!.x - button!.x)).toBeLessThanOrEqual(1);
    await clear(page).click();
    await expect(page).not.toHaveURL(/team=/);
    await expect(team(page)).toHaveValue('All');
    await expect(clear(page)).toBeDisabled();
  });
}

test('a shared link opens with its filters set, over the saved choice, and changing one replaces the URL', async ({
  gotoPage,
  page,
}) => {
  await gotoPage('/models?team=none&type=Custom&state=Unhealthy');
  await expect(team(page)).toHaveValue('No owner');
  await expect(page.getByRole('button', { name: 'Filters, 2 set' })).toBeVisible();
  await openFilters(page);
  await expect(page.getByRole('combobox', { name: 'Type', exact: true })).toHaveValue('Custom');
  await expect(page.getByRole('combobox', { name: 'State', exact: true })).toHaveValue('Unhealthy');
  await page.keyboard.press('Escape');
  await expect(clear(page)).toBeEnabled();
  for (const name of await page.getByTestId('model-row').getByTestId('row-state-text').allTextContents()) {
    expect(name).toContain('Unhealthy');
  }
  // Changing a filter replaces the URL entry: Back leaves the page, it does not walk the filters
  const entries = await page.evaluate(() => window.history.length);
  await openFilters(page);
  await pick(page, 'State', 'Healthy');
  await page.keyboard.press('Escape');
  await expect(page).toHaveURL(/state=Healthy/);
  expect(await page.evaluate(() => window.history.length)).toBe(entries);
  await clear(page).click();
  await expect(page).not.toHaveURL(/team=|type=|state=/);
});

test('the Alerts filters are in the URL too: a link with them opens filtered, and Clear filters empties the row', async ({
  gotoPage,
  page,
}) => {
  await gotoPage(`/alerts?severity=Sev2&model=${encodeURIComponent('custom/testdata-states')}`);
  await expect(page.getByRole('button', { name: 'Filters, 2 set' })).toBeVisible();
  await openFilters(page);
  await expect(page.getByRole('combobox', { name: 'Severity', exact: true })).toHaveValue('Sev2');
  await expect(page.getByRole('combobox', { name: 'Model', exact: true })).toHaveValue('testdata-states');
  await page.keyboard.press('Escape');
  await expect(clear(page)).toBeEnabled();
  await expect(page.getByTestId('alert-row').first()).toBeVisible();
  for (const text of await page.getByTestId('alert-row').locator('[data-col="severity"]').allTextContents()) {
    expect(text).toBe('Sev2');
  }
  await page.keyboard.press('Escape');
  await clear(page).click();
  await expect(page).not.toHaveURL(/severity=|model=|entity=/);
  await openFilters(page);
  await expect(page.getByRole('combobox', { name: 'Severity', exact: true })).toHaveValue('All');
  await expect(page.getByRole('combobox', { name: 'Model', exact: true })).toHaveValue('All');
  await page.keyboard.press('Escape');
  await expect(clear(page)).toBeDisabled();
});

test('Settings > Resource types: the Catalog and the search are in the URL, and Clear filters resets them', async ({
  gotoPage,
  page,
}) => {
  await gotoPage('/settings?tab=resource-types&catalog=aws&q=lambda');
  await expect(page.getByRole('combobox', { name: 'Catalog', exact: true })).toHaveValue('AWS');
  await expect(page.getByRole('textbox', { name: 'Search types' })).toHaveValue('lambda');
  await expect(clear(page)).toBeEnabled();
  await clear(page).click();
  await expect(page).not.toHaveURL(/catalog=|q=/);
  await expect(page.getByRole('combobox', { name: 'Catalog', exact: true })).toHaveValue('Azure');
  await expect(clear(page)).toBeDisabled();
  await page.getByRole('textbox', { name: 'Search types' }).fill('storage');
  await expect(page).toHaveURL(/q=storage/);
});

test("the Icons drawer's search is in the URL, with its own Clear filters", async ({ gotoPage, page }) => {
  await gotoPage('/settings?tab=resource-types&icons=1&iq=cloud');
  const drawer = page.getByRole('dialog');
  await expect(drawer.getByRole('textbox', { name: 'Search icons' })).toHaveValue('cloud');
  await expect(clear(drawer)).toBeEnabled();
  await clear(drawer).click();
  await expect(page).not.toHaveURL(/iq=/);
  await expect(clear(drawer)).toBeDisabled();
});

test('choosing the default again is not a filter: Clear filters stays disabled', async ({ gotoPage, page }) => {
  // One tenant, whatever the models are (the Tenant filter shows from two)
  await pinTenants(page, () => 'default');
  await gotoPage('/models');
  await expect(team(page)).toHaveValue('All');
  await pick(page, 'Team', 'No owner');
  await expect(clear(page)).toBeEnabled();
  // An Admin's default is All, so picking it is the default again, though the URL carries it
  await pick(page, 'Team', 'All');
  await expect(clear(page)).toBeDisabled();
  // There is one tenant here, so there is no Tenant filter
  await expect(page.getByRole('combobox', { name: 'Tenant', exact: true })).toHaveCount(0);
});

// The search box: the first control of the filter row on Commitments, Models, Alerts and Maintenance. Its text is `?q=`,
// narrows the list as you type, and Clear filters empties it.
for (const l of [
  { name: 'Commitments', path: '' },
  { name: 'Models', path: '/models' },
  { name: 'Alerts', path: '/alerts' },
  { name: 'Maintenance', path: '/maintenance' },
]) {
  test(`${l.name}: the search is in the URL and Clear filters empties it`, async ({ gotoPage, page }) => {
    await gotoPage(l.path);
    const search = page.getByRole('textbox', { name: 'Search', exact: true });
    await expect(clear(page)).toBeDisabled();
    await search.fill('zzz-no-such-name');
    await expect(page).toHaveURL(/q=zzz-no-such-name/);
    await expect(clear(page)).toBeEnabled();
    await clear(page).click();
    await expect(page).not.toHaveURL(/q=/);
    await expect(search).toHaveValue('');
    // A link with it opens narrowed
    await gotoPage(`${l.path}?q=zzz-no-such-name`);
    await expect(search).toHaveValue('zzz-no-such-name');
    await expect(page.getByTestId('model-row')).toHaveCount(0);
    await expect(page.getByTestId('alert-row')).toHaveCount(0);
  });
}

test('the search narrows the models by name as you type', async ({ gotoPage, page }) => {
  await gotoPage('/models');
  const rows = page.getByTestId('model-row');
  await expect(rows.first()).toBeVisible();
  const all = await rows.count();
  expect(all).toBeGreaterThan(1);
  await page.getByRole('textbox', { name: 'Search', exact: true }).fill('testdata-states');
  await expect(rows).toHaveCount(1);
  await expect(rows.first()).toContainText('testdata-states');
});

test('the Alerts search narrows by entity name, and an unknown #number says so', async ({ gotoPage, page }) => {
  await gotoPage('/alerts');
  const search = page.getByRole('textbox', { name: 'Search', exact: true });
  const rows = page.getByTestId('alert-row');
  await expect(rows.first()).toBeVisible();
  await search.fill('always degraded');
  await expect(rows.first()).toContainText('Always degraded');
  for (const text of await rows.allTextContents()) {
    expect(text).toContain('Always degraded');
  }
  await search.fill('#999999');
  await search.press('Enter');
  await expect(page.getByText('No incident has the number 999999.')).toBeVisible();
  await expect(search).toHaveValue('');
});
