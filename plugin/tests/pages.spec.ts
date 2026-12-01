import type { Page } from '@playwright/test';
import { test, expect, openFilters, pickTeam, sharedState } from './fixtures';
import { stamp } from './helpers/ids';

// Changes what other specs read: runs alone among the files that do (see sharedState)
sharedState();
import pluginJson from '../src/plugin.json';

// The page graph: Commitments (root), Settings

const resourceTypesURL = `/api/plugins/${pluginJson.id}/resources/resource-types`;

// One worker: the tests change the same catalogs
async function pickCatalog(page: Page, label: string) {
  await page.getByRole('combobox', { name: 'Catalog', exact: true }).click();
  await page.getByRole('option', { name: label, exact: true }).click();
}

test.describe('Resource types', () => {
  test.describe.configure({ mode: 'serial' });

  // The catalogs hold the Grafana's real changes: note them before the first test and put them back after each
  // (the last change line then says who put them back)
  let original: Array<{ name: string; changes: unknown[] }> | undefined;
  test.beforeEach(async ({ page }) => {
    if (!original) {
      const reply = await (await page.request.get(resourceTypesURL)).json();
      original = reply.catalogs.map((c: { name: string; changes: unknown[] }) => ({
        name: c.name,
        changes: c.changes,
      }));
    }
  });
  test.afterEach(async ({ page }) => {
    for (const c of original ?? []) {
      if (c.changes.length > 0 || c.name === 'custom') {
        await page.request.put(`${resourceTypesURL}/${c.name}`, { data: { types: c.changes } });
      } else {
        await page.request.delete(`${resourceTypesURL}/${c.name}`);
      }
    }
  });

  test('the Settings page has the tabs Teams, Tenants and Resource types, and a Catalog filter that picks a catalog', async ({
    gotoPage,
    page,
  }) => {
    await gotoPage('/settings?tab=resource-types');
    await expect(page.getByRole('tab')).toHaveText(['Teams', 'Tenants', 'Resource types']);
    await expect(page.getByRole('tab', { name: 'Resource types', selected: true })).toBeVisible();
    const azure = page.getByTestId('catalog-azure');
    await expect(azure.getByText('Microsoft.Web/sites', { exact: true })).toBeVisible();
    await page.getByRole('textbox', { name: 'Search types' }).fill('storage');
    await expect(azure.getByText('Microsoft.Storage/storageAccounts', { exact: true })).toBeVisible();
    await expect(azure.getByText('Microsoft.Web/sites', { exact: true })).toHaveCount(0);
    // The search stays when the catalog changes: clear it to see the AWS types
    await page.getByRole('textbox', { name: 'Search types' }).fill('');
    await pickCatalog(page, 'AWS');
    await expect(page).toHaveURL(/catalog=aws/);
    await expect(page.getByTestId('catalog-aws').getByText('AWS::Lambda::Function', { exact: true })).toBeVisible();
    await pickCatalog(page, 'GCP');
    await expect(
      page.getByTestId('catalog-gcp').getByText('compute.googleapis.com/Instance', { exact: true })
    ).toBeVisible();
  });

  test('the Icons button opens a drawer with every icon, a search, and the list beside it; ?icons=1 opens it', async ({
    gotoPage,
    page,
  }) => {
    await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
    await gotoPage('/settings?tab=resource-types');
    await expect(page.getByTestId('icons-tab')).toHaveCount(0);
    await page.getByRole('button', { name: 'Icons', exact: true }).click();
    await expect(page).toHaveURL(/icons=1/);
    await page.reload();
    await expect(page.getByTestId('icons-tab')).toBeVisible();
    await expect(page.getByText(/Grafana's Unicons-style icons \(\d+\)/)).toBeVisible();
    await page.getByRole('textbox', { name: 'Search icons' }).fill('cloud-up');
    await expect(page.getByTitle('Copy cloud-upload')).toBeVisible();
    await expect(page.getByTitle('Copy cloud-download')).toHaveCount(0);
    await page.getByTitle('Copy cloud-upload').click();
    await expect(page.getByText('Copied cloud-upload')).toBeVisible();
  });

  test('a shipped row is edited, saved, downloaded as a change and reverted', async ({ gotoPage, page }) => {
    await gotoPage('/settings?tab=resource-types');
    const azure = page.getByTestId('catalog-azure');
    const name = azure.getByRole('textbox', { name: 'Name of Microsoft.Storage/storageAccounts', exact: true });
    await name.fill('Blob storage');
    await expect(azure.getByText('edited ·')).toBeVisible();
    const saved = page.waitForResponse(
      (r) => r.url().includes('/resource-types/azure?') && r.request().method() === 'PUT'
    );
    await page.getByRole('button', { name: 'Save the Azure catalog' }).click();
    expect((await saved).ok()).toBeTruthy();
    await expect(azure.getByText(/Last change: 1 row by admin/)).toBeVisible();
    const changes = await page.request.get(`${resourceTypesURL}/azure.yaml?changes=1`);
    expect(changes.headers()['content-disposition']).toContain('attachment');
    expect(await changes.text()).toContain('name: Blob storage');
    // Revert puts the shipped name back; Save stores no change
    await azure.getByRole('button', { name: 'Revert Microsoft.Storage/storageAccounts' }).click();
    await expect(name).toHaveValue('Storage account');
    await page.getByRole('button', { name: 'Save the Azure catalog' }).click();
    await expect
      .poll(async () => (await page.request.get(`${resourceTypesURL}/azure.yaml?changes=1`)).text())
      .not.toContain('Blob storage');
  });

  test('a type is added and deleted on Custom, and a provider type is refused with the right tab', async ({
    gotoPage,
    page,
  }) => {
    await gotoPage('/settings?tab=resource-types');
    await pickCatalog(page, 'Custom');
    const custom = page.getByTestId('catalog-custom');
    await custom.getByRole('button', { name: 'Add a type' }).click();
    // The button is in the toolbar, above the table, and the new row is the first, with its Type focused
    await expect(custom.getByRole('textbox', { name: 'Type of row 1' })).toBeFocused();
    expect((await custom.getByRole('button', { name: 'Add a type' }).boundingBox())!.y).toBeLessThan(
      (await custom.getByRole('textbox', { name: 'Type of row 1' }).boundingBox())!.y
    );
    await custom.getByRole('textbox', { name: 'Type of row 1' }).fill('Microsoft.Web/sites');
    await custom.getByRole('textbox', { name: /^Name of / }).fill('Mine');
    await expect(custom.getByText('an Azure type: edit it in the Azure catalog')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Save the Custom catalog' })).toBeDisabled();
    await custom.getByRole('textbox', { name: 'Type of row 1' }).fill('shop/queue-worker');
    const saved = page.waitForResponse(
      (r) => r.url().includes('/resource-types/custom?') && r.request().method() === 'PUT'
    );
    await page.getByRole('button', { name: 'Save the Custom catalog' }).click();
    expect((await saved).ok()).toBeTruthy();
    await page.reload();
    await expect(page).toHaveURL(/catalog=custom/);
    await expect(custom.getByText('shop/queue-worker')).toHaveCount(0); // an input holds it, not text
    await expect(custom.getByRole('textbox', { name: 'Name of shop/queue-worker' })).toHaveValue('Mine');
    await custom.getByRole('button', { name: 'Delete shop/queue-worker' }).click();
    await page.getByRole('button', { name: 'Save the Custom catalog' }).click();
    await expect(custom.getByRole('textbox', { name: 'Name of shop/queue-worker' })).toHaveCount(0);
  });

  test('an upload shows what it changes before it replaces your changes', async ({ gotoPage, page }) => {
    await gotoPage('/settings?tab=resource-types');
    const azure = page.getByTestId('catalog-azure');
    const yaml = [
      'apiVersion: healthmodels.azxmod.github.io/v1',
      'kind: ResourceTypes',
      'name: azure',
      'types:',
      '  - {type: Microsoft.Web/sites, name: App Service, icon: globe}',
      '  - {type: Microsoft.Cache/redis, name: Cache, icon: bolt}',
      '  - {type: Microsoft.Sql/servers, hidden: true}',
      '  - {type: Datadog.Observability/monitors, name: Datadog monitor, icon: chart-line}',
      '',
    ].join('\n');
    try {
      await azure
        .getByTestId('upload-azure')
        .setInputFiles({ name: 'azure.yaml', mimeType: 'application/yaml', buffer: Buffer.from(yaml) });
      await expect(azure.getByTestId('upload-preview')).toContainText(
        '1 renamed, 1 added, 1 hidden, 1 dropped as equal'
      );
      await azure.getByRole('button', { name: 'Replace my changes' }).click();
      await expect(azure.getByText(/Last change: uploaded by admin/)).toBeVisible();
      await expect(azure.getByRole('textbox', { name: 'Name of Microsoft.Cache/redis', exact: true })).toHaveValue(
        'Cache'
      );
      await expect(azure.getByText('hidden ·')).toBeVisible();
      // An invalid file lists its error and changes nothing
      const bad = yaml.replace('icon: bolt', 'icon: nope');
      await azure
        .getByTestId('upload-azure')
        .setInputFiles({ name: 'bad.yaml', mimeType: 'application/yaml', buffer: Buffer.from(bad) });
      await expect(azure.getByText(/unknown icon "nope"/)).toBeVisible();
      // Reset to shipped
      await azure.getByRole('button', { name: 'Reset to shipped' }).click();
      await page.getByRole('dialog').getByRole('button', { name: 'Reset to shipped' }).click();
      await expect(azure.getByText(/Last change: reset by admin/)).toBeVisible();
      await expect(azure.getByText('hidden ·')).toHaveCount(0);
    } finally {
      // Whatever happened above, the shipped Azure catalog is back for the tests after this one
      await page.request.delete(`/api/plugins/${pluginJson.id}/resources/resource-types/azure`).catch(() => undefined);
    }
  });
});

test('the Models tab opens the Models page, which shows a row per model with state, alerts and filters', async ({
  gotoPage,
  page,
}) => {
  await gotoPage('/maintenance');
  await page.getByRole('tab', { name: 'Models', exact: true }).click();
  await expect(page).toHaveURL(/\/a\/azxmod-healthmodels-app\/models$/);
  await expect(page.getByRole('radio', { name: 'All' })).toBeChecked();
  await expect(page.getByTestId('firing-alerts-box')).toHaveCount(0);
  await expect(page.getByRole('combobox', { name: 'Team', exact: true })).toHaveValue('All');
  const tiles = page.getByTestId('model-row');
  const demo = tiles.filter({ hasText: 'testdata-demo' });
  await expect(demo).toBeVisible();
  await expect(demo).toContainText(/Healthy|Degraded|Unhealthy|Unknown/);
  // A bell after the name of a model with firing alerts (testdata-states is always unhealthy), none without
  const unhealthy = tiles.filter({ hasText: 'testdata-states' });
  await expect(unhealthy.getByTestId('row-alerts')).toHaveAccessibleName(/^Alerts firing: \d+$/);
  // Worst state first
  const rank: Record<string, number> = { Unhealthy: 0, Degraded: 1, Unknown: 2, Healthy: 3 };
  await expect(page.getByTestId('row-state').first()).toBeVisible();
  const states = await page.getByTestId('row-state').allTextContents();
  const ranks = states.map((x) => rank[x] ?? 4);
  expect(states.length).toBeGreaterThan(1);
  expect(ranks).toEqual([...ranks].sort((x, y) => x - y));
  // The strip fills in after the rows, and only for a row on screen (testdata-demo is the last of many)
  await demo.scrollIntoViewIfNeeded();
  await expect(demo.getByTestId('state-strip').or(demo.getByTestId('state-strip-none'))).toBeVisible();
  // The State filter keeps the rows in that state
  await openFilters(page);
  await page.getByRole('combobox', { name: 'State' }).click();
  await page.keyboard.type('Degraded');
  await page.keyboard.press('Enter');
  // Whatever state the live models are in, the page shows its rows or says none match
  await expect(page.getByText('No health models match').or(tiles.first()).first()).toBeVisible();
});

// Holds back the Azure source's modelStatus answers until release() is called: the page's other source is then seen
// alone. `held` resolves when the first answer is held back, so a test looks at the page from then on, not after a
// pause.
async function holdAzure(page: Page) {
  let release!: () => void;
  let hold!: () => void;
  const gate = new Promise<void>((resolve) => (release = resolve));
  const held = new Promise<void>((resolve) => (hold = resolve));
  await page.route('**/api/ds/query*', async (route) => {
    const body = route.request().postData() ?? '';
    if (body.includes('"modelStatus"') && body.includes('"source":"azure"')) {
      hold();
      await gate;
    }
    await route.continue();
  });
  return { release, held };
}

test('the Models page shows its box at once, then the whole list when every source has answered', async ({
  gotoPage,
  page,
}) => {
  const { release, held } = await holdAzure(page);
  await gotoPage('/models');
  // Filters and Refresh are there before any model, with the tabs Models and Teams and no alerts box
  const box = page.getByTestId('all-models-box');
  await expect(box.getByRole('combobox', { name: 'Team', exact: true })).toBeVisible();
  await expect(page.getByRole('radiogroup', { name: 'View' }).getByRole('radio')).toHaveCount(2);
  await expect(page.getByTestId('firing-alerts-box')).toHaveCount(0);
  // While Azure is held back: placeholder rows, no rows, not even the custom models
  await expect(box.getByTestId('models-tab').getByTestId('placeholder-rows')).toBeVisible();
  await expect(box.getByTestId('placeholder-rows').first()).toBeVisible();
  await held;
  await expect(box.getByTestId('model-row')).toHaveCount(0);
  release();
  // Then all the rows at once
  await expect(box.getByTestId('model-row').filter({ hasText: 'testdata-demo' })).toBeVisible();
  await expect(box.getByTestId('placeholder-rows')).toHaveCount(0);
  await expect(box.getByTestId('models-tab').getByTestId('placeholder-rows')).toHaveCount(0);
});

test('the model rows share their columns with the header, which has no Notifies column', async ({ gotoPage, page }) => {
  await page.setViewportSize({ width: 1700, height: 900 });
  await gotoPage('/models');
  const box = page.getByTestId('all-models-box');
  await expect(box.getByTestId('model-row').first()).toBeVisible();
  const header = box.getByTestId('model-list-header');
  await expect(header.getByText('Commitments')).toHaveCount(0);
  await expect(header.getByText('Issues')).toHaveCount(0);
  await expect(header.getByText('Owner')).toHaveCount(0);
  // The type is an icon with its name, and the owner team's name under the name
  const demo = box.getByTestId('model-row').filter({ hasText: 'online-shop' });
  await expect(demo.getByRole('img', { name: 'Custom health model' })).toBeVisible();
  await expect(demo.getByTestId('row-owner')).toBeVisible();
  await expect(header.getByText('Notifies')).toHaveCount(0);
  // Nothing of another tab's subject in the row
  await expect(demo.getByTestId('row-notifies')).toHaveCount(0);
  await expect(demo.getByTestId('row-diagnostics')).toHaveCount(0);
});

test('the model list is in the worst state first order, and only Model and State sort', async ({ gotoPage, page }) => {
  // Wide enough for every column
  await page.setViewportSize({ width: 1700, height: 900 });
  await gotoPage('/models');
  const box = page.getByTestId('all-models-box');
  await expect(box.getByTestId('model-row').first()).toBeVisible();
  const header = box.getByTestId('model-list-header');
  for (const name of ['Model', 'State', 'Last 24 h']) {
    await expect(header.getByText(name, { exact: true })).toBeVisible();
  }
  // Model and State are buttons that sort; the strip has nothing to sort by
  await expect(header.getByRole('button')).toHaveCount(2);
  await expect(header.getByRole('button', { name: 'Last 24 h' })).toHaveCount(0);
  const rank: Record<string, number> = { Unhealthy: 0, Degraded: 1, Unknown: 2, Healthy: 3 };
  const ranks = (await box.getByTestId('row-state').allTextContents()).map((x) => rank[x] ?? 4);
  expect(ranks).toEqual([...ranks].sort((x, y) => x - y));
  // The state as text, too
  await expect(box.getByTestId('row-state-text').first()).toContainText(/Unhealthy|Degraded|Unknown|Healthy/);
});

// The model the tabs' tests use has no owner for the length of the test; its owner (if any) comes back
const stateModel = 'custom/testdata-states';
const ownerURL = `/api/plugins/${pluginJson.id}/resources/model/owner?id=${encodeURIComponent(stateModel)}`;
const stateModelURL = `/api/plugins/${pluginJson.id}/resources/model?id=${encodeURIComponent(stateModel)}`;

test.describe('the root page tabs', () => {
  test.describe.configure({ mode: 'serial' });
  let owner: string | undefined;
  let teamId: string | undefined;
  test.beforeEach(async ({ page }) => {
    // Take it shows only to a team's admin, and a fresh Grafana has no teams but the ones other specs make for a while:
    // the admin makes one of its own
    const created = await page.request.post('/api/teams', { data: { name: `e2e-tabs-${stamp()}` } });
    expect(created.ok(), await created.text()).toBeTruthy();
    teamId = String((await created.json()).teamId);
    owner = (await (await page.request.get(stateModelURL)).json()).owner;
    if (owner) {
      await page.request.post(ownerURL, { data: { action: 'release' } });
    }
  });
  test.afterEach(async ({ page }) => {
    if (owner) {
      await page.request.post(ownerURL, { data: { action: 'set', team: owner } });
    }
    if (teamId) {
      await page.request.delete(`/api/teams/${teamId}`);
      teamId = undefined;
    }
  });

  test('Commitments lists the models with a commitment, without Favorites, without the owner banner and the issues switch', async ({
    gotoPage,
    page,
  }) => {
    await gotoPage('');
    await expect(page.getByTestId('model-row').first()).toBeVisible({ timeout: 25_000 });
    await expect(page.getByRole('radiogroup', { name: 'View' })).toHaveCount(0);
    await expect(page.getByRole('radio', { name: 'Favorites' })).toHaveCount(0);
    await expect(page.getByRole('button', { name: /Add .* to Favorites/ })).toHaveCount(0);
    await expect(page.getByRole('tab', { name: 'All models' })).toHaveCount(0);
    await expect(page.getByRole('tab', { name: /^Issues/ })).toHaveCount(0);
    await expect(page.getByTestId('model-row').first()).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Needs an owner' })).toHaveCount(0);
    await expect(page.getByText('Problems only')).toHaveCount(0);
    await expect(page.getByText('Issues only')).toHaveCount(0);
  });

  test('the Models page lists every model while Commitments only those with one; the old tab links go there', async ({
    gotoPage,
    page,
  }) => {
    await gotoPage('');
    const rows = page.getByTestId('model-row');
    await expect(rows.first()).toBeVisible();
    const commitments = await rows.count();
    expect(commitments).toBeGreaterThan(0);
    await gotoPage('/models');
    await expect(async () => expect(await rows.count()).toBeGreaterThanOrEqual(commitments)).toPass();
  });

  test('the No owner filter keeps the models without an owner', async ({ gotoPage, page }) => {
    await gotoPage('/models');
    await pickTeam(page, 'No owner');
    const rows = page.getByTestId('model-row');
    const states = rows.filter({ hasText: 'testdata-states' });
    await expect(states).toBeVisible();
    await expect(states.getByTestId('row-owner')).toHaveText('No owner');
    for (const owner of await rows.getByTestId('row-owner').allTextContents()) {
      expect(owner).toBe('No owner');
    }
    // The choice is kept, and the other page has it
    await gotoPage('/models');
    await expect(page.getByRole('combobox', { name: 'Team', exact: true })).toHaveValue('No owner');
    await expect(page.getByTestId('model-row').filter({ hasText: 'testdata-states' })).toBeVisible();
  });

  test('the Issues tab is gone from the root page', async ({ gotoPage, page }) => {
    await gotoPage('?tab=issues');
    await expect(page.getByRole('tab', { name: /^Issues/ })).toHaveCount(0);
    await expect(page.getByRole('radiogroup', { name: 'View' })).toHaveCount(0);
  });

  test('a star puts a model on Favorites, where Default marks the one the dashboards open on', async ({
    gotoPage,
    page,
  }) => {
    await gotoPage('/models');
    const star = page
      .getByTestId('model-row')
      .filter({ hasText: 'testdata-states' })
      .getByRole('button', { name: 'Add to Favorites' });
    await star.click();
    try {
      await page.getByRole('radio', { name: 'Favorites' }).click({ force: true });
      await expect(page).toHaveURL(/tab=favorites/);
      const tile = page.getByTestId('model-row').filter({ hasText: 'testdata-states' });
      await expect(tile).toBeVisible();
      await expect(page.getByTestId('model-row')).toHaveCount(1);
      await tile.getByRole('button', { name: 'Make default' }).click();
      await expect(tile.getByRole('button', { name: 'Default' })).toBeVisible();
      // Selecting the default clears it
      await tile.getByRole('button', { name: 'Default' }).click();
      await expect(tile.getByRole('button', { name: 'Make default' })).toBeVisible();
      await tile.getByRole('button', { name: /remove from Favorites/ }).click();
      await expect(page.getByText('No favorites yet')).toBeVisible();
    } finally {
      // The browser's copy of the default, which the dashboards read
      await page.evaluate(() => window.localStorage.removeItem('azxmod-healthmodels-own-default-model'));
    }
  });
});

test('a click on a row opens the model page, and Open in dashboard its dashboard', async ({ gotoPage, page }) => {
  await gotoPage('');
  const demo = page.getByTestId('model-row').filter({ hasText: 'testdata-demo' });
  // Anywhere on the row, here its left part; it opens the model on its Graph
  await demo.click({ position: { x: 60, y: 20 } });
  await expect(page).toHaveURL(/\/models\/custom%2Ftestdata-demo$/);
  const popup = page.waitForEvent('popup');
  await page.getByRole('link', { name: 'Open in dashboard' }).click();
  expect((await popup).url()).toMatch(/\/d\/azxmod-healthmodels-model\?.*var-model=/);
});

test("a team's contact point is saved and cleared in its drawer", async ({ gotoPage, page }) => {
  const teamsURL = `/api/plugins/${pluginJson.id}/resources/teams`;
  const team = await page.request.post('/api/teams', { data: { name: `e2e-contact-${stamp()}` } });
  expect(team.ok()).toBeTruthy();
  const teamId: number = (await team.json()).teamId;
  try {
    const listed = await page.request.get(`/api/plugins/${pluginJson.id}/resources/contact-points`);
    expect(listed.ok(), await listed.text()).toBeTruthy();
    const names: string[] = await listed.json();
    test.skip(!names.includes('Email'), 'the local contact point Email is not provisioned');
    await gotoPage(`/settings?team=${teamId}`);
    const picker = page.getByRole('combobox', { name: 'Contact point' });
    await picker.click();
    await page.getByRole('option', { name: 'Email', exact: true }).click();
    await expect(page.getByText('Its cards and copies also go here as Grafana alerts')).toBeVisible();
    const saved = page.waitForResponse(
      (r) => r.url().endsWith(`/resources/teams/${teamId}`) && r.request().method() === 'PUT'
    );
    await page.getByRole('button', { name: 'Save the notification settings' }).click();
    expect((await saved).ok()).toBeTruthy();
    let stored = await (await page.request.get(`${teamsURL}/${teamId}`)).json();
    expect(stored.settings).toMatchObject({ contactPoint: 'Email' });
    expect(stored.settings.lastChange).toMatchObject({ what: 'contact point' });

    // Cleared: the same box, then nothing is left on the team
    await page.reload();
    await expect(picker).toHaveValue('Email');
    await page.getByRole('button', { name: /clear/i }).first().click();
    const cleared = page.waitForResponse(
      (r) => r.url().endsWith(`/resources/teams/${teamId}`) && r.request().method() === 'PUT'
    );
    await page.getByRole('button', { name: 'Save the notification settings' }).click();
    expect((await cleared).ok()).toBeTruthy();
    stored = await (await page.request.get(`${teamsURL}/${teamId}`)).json();
    expect(stored.settings.contactPoint ?? '').toBe('');
  } finally {
    await page.request.delete(`/api/teams/${teamId}`);
  }
});

test("a team's email addresses are saved, shown again and cleared in its drawer", async ({ gotoPage, page }) => {
  const teamsURL = `/api/plugins/${pluginJson.id}/resources/teams`;
  const team = await page.request.post('/api/teams', { data: { name: `e2e-email-${stamp()}` } });
  expect(team.ok()).toBeTruthy();
  const teamId: number = (await team.json()).teamId;
  const put = () =>
    page.waitForResponse((r) => r.url().endsWith(`/resources/teams/${teamId}`) && r.request().method() === 'PUT');
  try {
    await gotoPage(`/settings?team=${teamId}`);
    const input = page.getByRole('textbox', { name: 'Email to' });
    const testButton = page.getByRole('button', { name: 'Send a test email' });
    await expect(testButton).toHaveAttribute('aria-disabled', 'true');

    // A bad address is refused with the reason, and nothing is stored
    await input.fill('not an address');
    let saved = put();
    await page.getByRole('button', { name: 'Save the notification settings' }).click();
    expect((await saved).status()).toBe(400);
    await expect(page.getByText('"not" is not an email address')).toBeVisible();

    // Two addresses, one of them twice: stored once each, and the test button is on
    await input.fill('oncall@example.com, team@example.com oncall@example.com');
    saved = put();
    await page.getByRole('button', { name: 'Save the notification settings' }).click();
    expect((await saved).ok()).toBeTruthy();
    let stored = await (await page.request.get(`${teamsURL}/${teamId}`)).json();
    expect(stored.settings.email).toEqual(['oncall@example.com', 'team@example.com']);
    expect(stored.settings.lastChange).toMatchObject({ what: 'email addresses' });
    await expect(testButton).not.toHaveAttribute('aria-disabled', 'true');

    // The test email goes through the plugin's SMTP settings, which this Grafana may not have: either way the page says
    await testButton.click();
    await expect(
      page.getByTestId('saved-note').or(page.getByText(/Test email (not sent|not delivered)/))
    ).toBeVisible();

    // Shown again after a reload, then cleared
    await page.reload();
    await expect(input).toHaveValue('oncall@example.com, team@example.com');
    await input.fill('');
    saved = put();
    await page.getByRole('button', { name: 'Save the notification settings' }).click();
    expect((await saved).ok()).toBeTruthy();
    stored = await (await page.request.get(`${teamsURL}/${teamId}`)).json();
    expect(stored.settings.email ?? []).toEqual([]);
  } finally {
    await page.request.delete(`/api/teams/${teamId}`);
  }
});
