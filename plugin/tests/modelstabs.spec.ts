import { flipPostCards } from './postCards';
import type { Page } from '@playwright/test';

import { test, expect } from './fixtures';
import { stamp } from './helpers/ids';
import pluginJson from '../src/plugin.json';

// The Models and Teams pages: the Team filter is kept per viewer, and the URL carries an open drawer.
test.describe.configure({ mode: 'serial' });
const other = 'custom/testdata-states';
const teamsURL = `/api/plugins/${pluginJson.id}/resources/teams`;
const run = stamp();

// A fresh Grafana has no teams: the specs that need some make their own and delete them. Grafana's teams are read at
// most every 30 s, so a team made a moment ago may take a reload or two to be listed.
async function makeTeams(page: Page, names: string[]): Promise<number[]> {
  const ids: number[] = [];
  for (const name of names) {
    const r = await page.request.post('/api/teams', { data: { name } });
    expect(r.ok(), await r.text()).toBeTruthy();
    ids.push((await r.json()).teamId);
  }
  return ids;
}

async function dropTeams(page: Page, ids: number[]) {
  for (const id of ids) {
    await page.request.delete(`/api/teams/${id}`);
  }
}

async function teamsListed(page: Page, names: string[]) {
  await expect(async () => {
    await page.goto(`/a/${pluginJson.id}/settings`);
    for (const n of names) {
      await expect(page.getByTestId('team-row').filter({ hasText: n })).toBeVisible({ timeout: 4000 });
    }
  }).toPass({ timeout: 75000 });
}

test('the Models page and the Settings Teams tab keep the filter, and Back walks between them', async ({
  gotoPage,
  page,
}) => {
  test.setTimeout(120000);
  const name = `e2e-tabs-${run}`;
  const ids = await makeTeams(page, [name]);
  try {
    await teamsListed(page, [name]);
    await gotoPage('/models');
    const menu = page.getByTestId('data-testid navigation mega-menu');
    await expect(page.getByRole('radio', { name: 'All' })).toBeChecked();
    await expect(page.getByTestId('model-row').first()).toBeVisible();

    // A filter set on Models is still there after a visit to Teams
    const team = page.getByRole('combobox', { name: 'Team', exact: true });
    await team.click();
    await page.getByRole('option', { name: 'All', exact: true }).click();
    await expect(team).toHaveValue('All');
    const rows = await page.getByTestId('model-row').count();

    await menu.getByRole('link', { name: 'Settings', exact: true }).click();
    await expect(page).toHaveURL(/\/settings$/);
    await expect(page.getByTestId('team-row').first()).toBeVisible();
    await expect(page.getByTestId('model-row')).toHaveCount(0);
    // Back to the app through its menu entry (Commitments), then its Models tab
    await menu.getByRole('link', { name: 'AzX Health Models', exact: true }).first().click();
    await page.getByRole('tab', { name: 'Models', exact: true }).click();
    await expect(page).toHaveURL(/\/models$/);
    await expect(team).toHaveValue('All');
    await expect(page.getByTestId('model-row')).toHaveCount(rows);

    // Back walks Models, Commitments, Teams
    await page.goBack();
    await expect(page).not.toHaveURL(/\/models$/);
    await page.goBack();
    await expect(page).toHaveURL(/\/settings$/);
  } finally {
    await dropTeams(page, ids);
  }
});

test("a click anywhere on a team's row opens its drawer in place, and its name is not a link", async ({
  gotoPage,
  page,
}) => {
  const teams: Array<{ id: string; name: string }> = await (await page.request.get(teamsURL)).json();
  const app = teams.find((t) => t.name === 'Application team');
  test.skip(!app, 'no Application team (scripts/dev/teams.sh creates it)');
  await gotoPage('/settings');
  const drawer = page.getByRole('dialog');
  await page.getByRole('link', { name: 'Team settings of Application team', exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/settings\\?team=${app!.id}$`));
  await expect(drawer.getByRole('heading', { name: 'Application team' })).toBeVisible();
  await drawer.getByRole('button', { name: 'Close' }).click();
  await expect(drawer).toHaveCount(0);

  // The name is text, not a link; a click on it (anywhere on the row) opens the drawer
  await expect(page.getByRole('link', { name: 'Application team', exact: true })).toHaveCount(0);
  await page
    .getByTestId('team-row')
    .filter({ hasText: 'Application team' })
    .click({ position: { x: 60, y: 20 } });
  await expect(page).toHaveURL(new RegExp(`/settings\\?team=${app!.id}$`));
  await expect(drawer.getByRole('heading', { name: 'Application team' })).toBeVisible();
});

test("a model's owner opens that team's drawer on the Teams page, and Back returns to the model", async ({
  gotoPage,
  page,
}) => {
  const model = 'custom/online-shop';
  await gotoPage(`/models/${encodeURIComponent(model)}?tab=settings`);
  const settings = page.getByTestId('model-settings');
  await expect(settings.getByRole('heading', { name: 'Notifications', exact: true })).toBeVisible();
  const owner = settings.getByRole('link').filter({ hasText: /team$/ }).first();
  test.skip((await owner.count()) === 0, 'the model has no owner link');
  await owner.click();
  await expect(page).toHaveURL(/\/settings\?team=\d+$/);
  await expect(page.getByRole('dialog').getByRole('heading', { name: /team/ })).toBeVisible();
  await page.goBack();
  await expect(page).toHaveURL(new RegExp(`/models/${encodeURIComponent(model).replace(/%/g, '%')}\\?tab=settings`));
  await expect(
    page.getByTestId('model-settings').getByRole('heading', { name: 'Notifications', exact: true })
  ).toBeVisible();
});

test('a click on a row opens the model page, an unsaved change is asked about before leaving it, and Back goes to the list', async ({
  gotoPage,
  page,
}) => {
  await gotoPage('/models');
  await expect(page.getByTestId('model-row').first()).toBeVisible();
  await page.getByRole('link', { name: 'Open testdata-states', exact: true }).click({ position: { x: 40, y: 20 } });
  await expect(page).toHaveURL(new RegExp(`/models/${encodeURIComponent(other)}$`));
  await page.getByRole('tab', { name: 'Settings' }).click();
  const settings = page.getByTestId('model-settings');
  await expect(settings.getByRole('heading', { name: 'Notifications', exact: true })).toBeVisible();

  // An unsaved change is asked about before the page is left for another one
  await flipPostCards(settings);
  await page.getByRole('link', { name: 'Models', exact: true }).first().click();
  await expect(page.getByRole('dialog', { name: 'Unsaved changes' })).toBeVisible();
  await page.getByRole('button', { name: 'Keep editing' }).click();
  await expect(page).toHaveURL(/\/models\/custom%2Ftestdata-states\?tab=settings$/);
  await page.getByRole('link', { name: 'Models', exact: true }).first().click();
  await page.getByRole('button', { name: 'Discard' }).click();
  await expect(page).toHaveURL(/\/models$/);
});

test("a click on another team's row switches the team drawer, and asks about unsaved changes", async ({ page }) => {
  test.setTimeout(120000);
  const names = [`e2e-switch-a-${run}`, `e2e-switch-b-${run}`];
  const ids = await makeTeams(page, names);
  try {
    await teamsListed(page, names);
    const open = () => new URL(page.url()).searchParams.get('team');
    await page.getByRole('link', { name: `Team settings of ${names[0]}`, exact: true }).click();
    const drawer = page.getByRole('dialog');
    await expect(drawer.getByRole('heading', { name: names[0], exact: true })).toBeVisible();
    await expect(drawer.getByRole('combobox', { name: 'Switch team' })).toHaveCount(0);
    const first = open();
    // The other team's row switches it
    await page
      .getByRole('link', { name: `Team settings of ${names[1]}`, includeHidden: true })
      .click({ position: { x: 40, y: 20 } });
    await expect(async () => expect(open()).not.toBe(first)).toPass();
    await expect(drawer.getByRole('heading', { name: names[1], exact: true })).toBeVisible();

    // An unsaved change is asked about before it switches
    await drawer.getByRole('textbox', { name: 'Teams channel' }).fill('19:e2e-not-saved@thread.tacv2');
    await page
      .getByRole('link', { name: `Team settings of ${names[0]}`, includeHidden: true })
      .click({ position: { x: 40, y: 20 } });
    await expect(page.getByRole('dialog', { name: 'Unsaved changes' })).toBeVisible();
    await page.getByRole('button', { name: 'Keep editing' }).click();
    await expect(drawer.getByRole('heading', { name: names[1], exact: true })).toBeVisible();
    await page
      .getByRole('link', { name: `Team settings of ${names[0]}`, includeHidden: true })
      .click({ position: { x: 40, y: 20 } });
    await page.getByRole('button', { name: 'Discard' }).click();
    await expect(drawer.getByRole('heading', { name: names[0], exact: true })).toBeVisible();

    await page.goBack();
    await expect(page).not.toHaveURL(/team=/);
    await expect(page.getByRole('dialog')).toHaveCount(0);
  } finally {
    await dropTeams(page, ids);
  }
});
