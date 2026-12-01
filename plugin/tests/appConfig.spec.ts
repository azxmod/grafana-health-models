import { test, expect, sharedState } from './fixtures';

// Changes what other specs read: runs alone among the files that do (see sharedState)
sharedState();
import pluginJson from '../src/plugin.json';

const settingsURL = `/api/plugins/${pluginJson.id}/settings`;

const isManaged = async (page: import('@playwright/test').Page) =>
  (await (await page.request.get(settingsURL)).json()).jsonData?.managed === true;

// Provisioned settings (jsonData.managed) are read-only rows: nothing to save then. An editable page has one secondary
// Save settings, enabled when something changed.
test('has the tabs by task, and Save settings only in an editable page', async ({ appConfigPage, page }) => {
  for (const name of ['Teams', 'Email', 'Images', 'Database', 'Advanced']) {
    await expect(page.getByRole('tab', { name })).toBeVisible();
  }
  const save = page.getByRole('button', { name: /save settings/i });
  if (await isManaged(page)) {
    await expect(
      page.getByText('Set by provisioning: change these in the environment and restart Grafana.')
    ).toBeVisible();
    await expect(save).toHaveCount(0);
    return;
  }
  await expect(save).toBeDisabled();
  await page.getByRole('tab', { name: 'Advanced' }).click();
  await page.getByRole('textbox', { name: 'Flapping changes per hour' }).fill('7');
  await expect(save).toBeEnabled();
});

test('the Teams tab asks for the bot, read-only rows with their variable while the settings are managed', async ({
  appConfigPage,
  page,
}) => {
  const appId = page.getByLabel('Teams bot app ID', { exact: true });
  if (await isManaged(page)) {
    await expect(appId).toHaveCount(0);
    await expect(page.getByText('GRAFANA_TEAMS_BOT_APP_ID')).toBeVisible();
    await expect(page.getByText('GRAFANA_TEAMS_BOT_APP_SECRET')).toBeVisible();
  } else {
    await expect(appId).toBeEnabled();
    await expect(page.getByLabel('Teams bot tenant ID', { exact: true })).toBeVisible();
    await expect(page.getByLabel('Teams bot secret', { exact: true })).toBeVisible();
  }
});

test('the Database tab shows the plugin database, SQLite by default, and that it answers', async ({
  appConfigPage,
  page,
}) => {
  await page.getByRole('tab', { name: 'Database' }).click();
  await expect(page).toHaveURL(/tab=database/);
  const box = page.locator('section', { has: page.getByRole('heading', { name: 'Database', exact: true }) });
  await expect(box.getByRole('status')).toContainText(/Connected, schema \d+/);
});

test('the Database tab has the retentions, the timeline one among them', async ({ appConfigPage, page }) => {
  await page.getByRole('tab', { name: 'Database' }).click();
  if (await isManaged(page)) {
    await expect(page.getByText('GRAFANA_RECORDS_RETENTION')).toBeVisible();
    await expect(page.getByText('GRAFANA_TIMELINE_RETENTION')).toBeVisible();
  } else {
    await expect(page.getByLabel('Records kept', { exact: true })).toBeVisible();
    await expect(page.getByLabel('Timeline kept', { exact: true })).toBeVisible();
  }
});

test('the Images tab has Draw images and the theme', async ({ appConfigPage, page }) => {
  await page.getByRole('tab', { name: 'Images' }).click();
  await expect(page).toHaveURL(/tab=images/);
  if (await isManaged(page)) {
    await expect(page.getByText('GRAFANA_RENDERING_ENABLED')).toBeVisible();
    await expect(page.getByText('GRAFANA_RENDERING_IMAGE_THEME')).toBeVisible();
  } else {
    await expect(page.getByRole('switch', { name: 'Draw images' })).toBeVisible();
    await expect(page.getByRole('radio', { name: 'Dark' })).toBeVisible();
    await expect(page.getByRole('radio', { name: 'Both' })).toBeVisible();
  }
  // The images drawn are on the Diagnostics page's Rendering tab
  await expect(page.getByRole('table')).toHaveCount(0);
});

test('the Advanced tab has the internal address and the flapping rules', async ({ appConfigPage, page }) => {
  await page.getByRole('tab', { name: 'Advanced' }).click();
  if (await isManaged(page)) {
    await expect(page.getByText('GRAFANA_INTERNAL_URL')).toBeVisible();
    await expect(page.getByText('GRAFANA_REOPEN_WITHIN')).toBeVisible();
  } else {
    await expect(page.getByRole('textbox', { name: "Grafana's internal address" })).toBeEnabled();
    await expect(page.getByRole('textbox', { name: 'Reopen within' })).toBeEnabled();
  }
});

test('shows the state encryption key as set, never its value', async ({ appConfigPage, page }) => {
  const key = page.getByRole('textbox', { name: 'State encryption key' });
  if (await isManaged(page)) {
    // Provisioned from GRAFANA_STATE_ENCRYPTION_KEY: Set, not a control
    await expect(key).toHaveCount(0);
    await expect(page.getByText('GRAFANA_STATE_ENCRYPTION_KEY')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Generate' })).toHaveCount(0);
  } else {
    await expect(key).toBeVisible();
    await expect(page.getByRole('button', { name: /^(Generate|Reset)$/ })).toBeVisible();
  }
});
