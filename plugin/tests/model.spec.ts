import { flipPostCards } from './postCards';
import type { Page } from '@playwright/test';

import { test, expect, sharedState } from './fixtures';

// Changes what other specs read: runs alone among the files that do (see sharedState)
sharedState();
import pluginJson from '../src/plugin.json';

// The custom TestData model (stack/models/custom/testdata-demo.yaml): its settings are saved back as they were
const model = 'custom/testdata-demo';
const other = 'custom/testdata-states';
// A row of the Models page opens the model's page, on its Graph
const cog = (page: Page, name: string) => page.getByRole('link', { name: `Open ${name}`, exact: true });
const settingsTab = (page: Page) => page.getByRole('tab', { name: 'Settings' }).click();
const modelURL = `/api/plugins/${pluginJson.id}/resources/model?id=${encodeURIComponent(model)}`;

test('the model page saves a model setting', async ({ gotoPage, page }) => {
  const before = (await (await page.request.get(modelURL)).json()).settings;
  try {
    await gotoPage(`/models/${encodeURIComponent(model)}?tab=settings`);
    await expect(page.getByRole('heading', { name: 'Notifications', exact: true })).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Teams' })).toBeVisible();
    const switchOn = page.getByRole('switch', { name: 'Post alert cards' });
    const was = await switchOn.isChecked();
    await flipPostCards(page);
    await expect(page.getByTestId('unsaved-note')).toBeVisible();
    const saved = page.waitForResponse((r) => r.url().includes('/resources/model?') && r.request().method() === 'PUT');
    await page.getByRole('button', { name: 'Save the notification settings' }).click();
    expect((await saved).ok()).toBeTruthy();
    await expect(page.getByTestId('saved-note')).toBeVisible();
    const after = (await (await page.request.get(modelURL)).json()).settings;
    expect(after.notifications ?? true).toBe(!was);
  } finally {
    await page.request.put(modelURL, { data: { notifications: before.notifications ?? true } });
  }
});

test('a row opens the model page, saves a setting, and asks about unsaved changes before leaving', async ({
  gotoPage,
  page,
}) => {
  const before = (await (await page.request.get(modelURL)).json()).settings;
  try {
    await gotoPage('/models');
    await expect(page.getByTestId('placeholder-rows')).toHaveCount(0);

    // The row opens the model's page, on its Graph
    await cog(page, 'testdata-demo').click({ position: { x: 40, y: 20 } });
    await expect(page).toHaveURL(new RegExp(`/models/${encodeURIComponent(model)}$`));
    await settingsTab(page);
    const settings = page.getByTestId('model-settings');
    await expect(settings.getByRole('heading', { name: 'Notifications', exact: true })).toBeVisible();
    await expect(page).toHaveURL(new RegExp(`/models/${encodeURIComponent(model)}\\?tab=settings$`));

    // A saved setting is stored
    const switchOn = settings.getByRole('switch', { name: 'Post alert cards' });
    const was = await switchOn.isChecked();
    await flipPostCards(settings);
    const saved = page.waitForResponse((r) => r.url().includes('/resources/model?') && r.request().method() === 'PUT');
    await settings.getByRole('button', { name: 'Save the notification settings' }).click();
    expect((await saved).ok()).toBeTruthy();
    await expect(settings.getByTestId('saved-note')).toBeVisible();
    expect((await (await page.request.get(modelURL)).json()).settings.notifications ?? true).toBe(!was);
    // The Settings box shows who changed what, and when
    const settingsBox = settings
      .locator('section')
      .filter({ has: page.getByRole('heading', { name: 'Notifications', exact: true }) });
    const lastChange = (await settingsBox.getByText(/^Last change: /).innerText()).replace('Last change: ', '');
    expect(lastChange).toContain(was ? 'notifications off' : 'notifications on');

    // An unsaved change is asked about before the page is left
    await flipPostCards(settings);
    await page.getByRole('link', { name: 'Models', exact: true }).first().click();
    await expect(page.getByRole('dialog', { name: 'Unsaved changes' })).toBeVisible();
    await page.getByRole('button', { name: 'Keep editing' }).click();
    await expect(page).toHaveURL(new RegExp(`/models/${encodeURIComponent(model)}\\?tab=settings$`));
    await page.getByRole('link', { name: 'Models', exact: true }).first().click();
    await page.getByRole('button', { name: 'Discard' }).click();
    await expect(page).toHaveURL(/\/models$/);
  } finally {
    await page.request.put(modelURL, { data: { notifications: before.notifications ?? true } });
  }
});

test('a model page opens by its link, its tabs are in the address, and Back returns to the list', async ({
  gotoPage,
  page,
}) => {
  await gotoPage('/models');
  // The list is settled once every source has answered: a click before would land on rows about to be replaced
  await expect(page.getByTestId('placeholder-rows')).toHaveCount(0);
  await cog(page, 'testdata-demo').click({ position: { x: 40, y: 20 } });
  await settingsTab(page);
  await expect(
    page.getByTestId('model-settings').getByRole('heading', { name: 'Notifications', exact: true })
  ).toBeVisible();
  await page.goBack();
  await page.goBack();
  await expect(page).toHaveURL(/\/models$/);

  // Graph is the first tab and has no parameter; the others are `?tab=`
  await gotoPage(`/models/${encodeURIComponent(model)}`);
  for (const [name, tab] of [
    ['Commitments', 'commitments'],
    ['Maintenance', 'maintenance'],
    ['Alerts', 'alerts'],
    ['Settings', 'settings'],
    ['Graph', undefined],
  ] as const) {
    await page.getByRole('tab', { name, exact: true }).click();
    await expect(page).toHaveURL(new RegExp(`/models/${encodeURIComponent(model)}${tab ? `\\?tab=${tab}` : ''}$`));
  }
});

test('the maintenance drawer opens over the model page with its own mask, and a row of the list opens the Graph', async ({
  gotoPage,
  page,
}) => {
  await gotoPage(`/models/${encodeURIComponent(model)}?tab=maintenance`);
  await page.getByTestId('model-maintenance').getByRole('button', { name: 'Schedule maintenance' }).click();
  await expect(page.getByRole('heading', { name: 'Schedule maintenance', level: 3 })).toBeVisible();
  const mask = await page.evaluate(() =>
    Array.from(document.querySelectorAll('.rc-drawer-mask')).map((m) => getComputedStyle(m).pointerEvents)
  );
  expect(mask).toEqual(['auto']);
  await page.getByRole('button', { name: 'Cancel' }).click();
  await expect(page.getByRole('dialog')).toHaveCount(0);

  await gotoPage('/models');
  await page.getByRole('link', { name: 'Open testdata-states', exact: true }).click({ position: { x: 40, y: 20 } });
  await expect(page).toHaveURL(new RegExp(`/models/${encodeURIComponent(other)}$`));
  await expect(page.getByTestId('model-graph')).toBeVisible();
});
