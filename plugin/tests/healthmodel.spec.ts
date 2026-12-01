import { test, expect } from './fixtures';

// The one Health model dashboard: Entity All is the model (graph, tabs), an entity adds its header and tabs, a click on
// a card picks the entity, and the root card, being the model, goes back to All. Custom models only (no Azure).

const URL = '/d/azxmod-healthmodels-model/health-model?var-model=custom%2Fonline-shop&kiosk';

test('Entity All shows the model: the graph and the Timeline, Commitments and Incidents tabs', async ({ page }) => {
  await page.goto(URL);
  await expect(page.getByTestId('health-graph-card').first()).toBeVisible();
  for (const tab of ['Timeline', 'Commitments', 'Incidents']) {
    await expect(page.getByRole('tab', { name: tab })).toBeVisible();
  }
  // No entity header while no entity is picked
  await expect(page.getByTestId('entity-header')).toHaveCount(0);
});

test('a card click picks the entity; its header and tabs show; the root card goes back to All', async ({ page }) => {
  await page.goto(URL);
  await page.getByTestId('health-graph-card').filter({ hasText: 'Checkout' }).first().click();
  await expect(page).toHaveURL(/var-entity=checkout/);
  const header = page.getByTestId('entity-header');
  await expect(header).toContainText('Checkout');
  // The facts sit in their slots, a fact that doesn't apply is a dash (the resource type, tags and Azure resource only where there is one)
  for (const label of ['Objective', 'Incidents', 'Roll-up']) {
    await expect(header.getByText(label, { exact: true })).toBeVisible();
  }
  // A Standard impact has no fact
  await expect(header.getByText('Impact', { exact: true })).toHaveCount(0);
  await expect(page.getByRole('tab', { name: 'Signals' })).toBeVisible();
  await expect(page.getByRole('tab', { name: 'Incidents' })).toBeVisible();
  // The root is the model (a pick zooms the graph in, so the root card may be off screen: click it by event)
  await page.getByTestId('health-graph-card').filter({ hasText: 'Online shop' }).first().dispatchEvent('click');
  await expect(page.getByTestId('entity-header')).toHaveCount(0);
});

test('a Limited entity shows its impact in the header', async ({ page }) => {
  await page.goto(URL + '&var-entity=reporting');
  await expect(page.getByTestId('entity-header').getByText('Impact', { exact: true })).toBeVisible();
  await expect(page.getByTestId('entity-header')).toContainText('Limited');
});

test('the one picker is Health model; the entity is hidden but in the address', async ({ page }) => {
  await page.goto(URL.replace('&kiosk', '') + '&var-entity=checkout');
  const label = (name: string) => page.getByTestId(`data-testid Dashboard template variables submenu Label ${name}`);
  await expect(label('Health model')).toBeVisible();
  await expect(label('Models')).toHaveCount(0);
  await expect(label('Nested entities')).toHaveCount(0);
  await expect(label('Entity')).toHaveCount(0);
  await expect(page).toHaveURL(/var-entity=checkout/);
});

test('the header has a × that goes back to the model', async ({ page }) => {
  await page.goto(URL + '&var-entity=checkout');
  await page.getByRole('button', { name: 'Back to the model' }).click();
  await expect(page).not.toHaveURL(/var-entity=checkout/);
  await expect(page.getByTestId('entity-header')).toHaveCount(0);
});

test('the graph search finds an entity by part of its name and picks it', async ({ page }) => {
  await page.goto(URL);
  await expect(page.getByTestId('health-graph-card').first()).toBeVisible();
  await page.getByTestId('graph-find').click();
  const box = page.getByRole('textbox', { name: 'Find an entity' });
  await box.fill('heck');
  await expect(page.getByRole('option', { name: /Checkout/ })).toBeVisible();
  await box.press('Enter');
  await expect(page).toHaveURL(/var-entity=checkout/);
  await expect(page.getByTestId('entity-header')).toContainText('Checkout');
  await expect(page.getByTestId('graph-search')).toHaveCount(0);
  // Nothing matches: it says so
  await page.getByTestId('graph-find').click();
  await page.getByRole('textbox', { name: 'Find an entity' }).fill('zzzz');
  await expect(page.getByText('No entity matches')).toBeVisible();
});

const SHOP = '/d/azxmod-healthmodels-model/health-model?var-model=custom%2Fstorefront&kiosk';
const LOOKUPS = '&var-entity=gateway%7Cgateway-lookup';

test('the entity is one tile: the tab is in the address, opens from a link and changes with a click', async ({
  page,
}) => {
  await page.goto(`${URL}&var-entity=checkout&entityTab=signals`);
  const tile = page.getByTestId('entity-tile');
  await expect(tile.getByTestId('entity-header')).toContainText('Checkout');
  await expect(tile.getByRole('tab', { name: 'Signals' })).toHaveAttribute('aria-selected', 'true');
  await expect(tile.getByTestId('signals-list')).toBeVisible();
  await tile.getByRole('tab', { name: 'Incidents' }).click();
  await expect(page).toHaveURL(/entityTab=incidents/);
  await expect(tile.getByTestId('entity-tab-content-incidents')).toBeVisible();
});

test('the Health model picker lists the main models first, then the nested ones named for where they are nested; an old var-scope link opens', async ({
  page,
}) => {
  await page.goto(URL.replace('&kiosk', '').replace('online-shop', 'storefront') + '&var-scope=all&var-nested=off');
  const picker = page.getByRole('combobox').first();
  await expect(page).toHaveURL(/var-model=custom%2Fstorefront/);
  // Only the Health model picker is left
  await expect(page.getByTestId('data-testid Dashboard template variables submenu Label Models')).toHaveCount(0);
  await expect(page.getByTestId('data-testid Dashboard template variables submenu Label Nested entities')).toHaveCount(
    0
  );
  await picker.click();
  // Filtered to what the nested ones are named by, so they are in the (virtual) list
  await picker.fill(' · in ');
  await expect.poll(() => page.getByRole('option').count()).toBeGreaterThan(0);
  const options = await page.getByRole('option').allTextContents();
  expect(options.every((o) => o.includes(' · in ') || o === ' · in ')).toBe(true);
  // The main models come first: with nothing typed the first option is not a nested one
  await picker.fill('');
  await expect.poll(() => page.getByRole('option').count()).toBeGreaterThan(0);
  expect(await page.getByRole('option').first().textContent()).not.toContain(' · in ');
});

test('picking a nested entity lights its group with one closed line, the pointer lights nothing, no outline has a name', async ({
  page,
}) => {
  await page.goto(SHOP);
  await expect(page.getByTestId('health-graph-card').first()).toBeVisible();
  // Nothing picked: no group lit
  await expect(page.getByTestId('nested-frame').first()).toBeAttached();
  await expect(page.getByTestId('picked-frame')).toHaveCount(0);
  await page.goto(SHOP + LOOKUPS);
  await expect(page.getByTestId('picked-frame')).toHaveCount(1);
  await expect(page.locator('[data-testid="nested-frame"][data-highlight="true"]')).toHaveCount(1);
  // The other groups stay as they are, and nothing carries a name
  expect(await page.getByTestId('nested-frame').count()).toBeGreaterThan(1);
  await expect(page.getByTestId('outline-tag')).toHaveCount(0);
  await expect(page.getByTestId('frame-label')).toHaveCount(0);
  // The lit line is one closed path
  const d = (await page.getByTestId('picked-frame').getAttribute('d')) ?? '';
  expect(d.match(/M/g)).toHaveLength(1);
  expect(d.match(/Z/g)).toHaveLength(1);
  // The pointer over another card changes nothing
  const cards = page.getByTestId('health-graph-card');
  for (let i = 0; i < 3; i++) {
    await cards.nth(i).dispatchEvent('mouseover');
  }
  await expect(page.getByTestId('picked-frame')).toHaveCount(1);
  await expect(page.locator('[data-highlight="true"]')).toHaveCount(1);
});
