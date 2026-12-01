import { flipPostCards } from './postCards';
import { test, expect } from './fixtures';
import { stamp } from './helpers/ids';

// The model page, /models/<model ID>: the tabs Graph | Commitments | Maintenance | Alerts | Settings, Graph first and
// the default

const model = 'custom/online-shop';
const enc = encodeURIComponent;
const states = enc('custom/testdata-states');
// A card of another model (its hover says "Opens <model>")
const contextCard = (page: import('@playwright/test').Page, name: RegExp | string) =>
  page
    .getByTestId('model-graph')
    .getByTestId('health-graph-card')
    .filter({ has: page.locator('title', { hasText: name }) });
const transformOf = (page: import('@playwright/test').Page) =>
  page.locator('[data-testid="model-graph"] svg > g').first().getAttribute('transform');

test('the page has the model in its title, the toolbar and the tabs, Graph first', async ({ gotoPage, page }) => {
  await gotoPage(`/models/${enc(model)}`);
  await expect(page.getByTestId('model-page-title')).toHaveText('online-shop');
  await expect(page.getByTestId('model-page-state')).toContainText(/Healthy|Degraded|Unhealthy|Unknown/);
  await expect(page.getByTestId('model-page-owner')).toContainText(/team|No owner/);
  // The toolbar: Open in dashboard, in a new tab, and no app-wide Settings button; the breadcrumb names Models
  const open = page.getByTestId('model-open-dashboard');
  await expect(open).toHaveText('Open in dashboard');
  await expect(open).toHaveAttribute('href', /\/d\/azxmod-healthmodels-model\?.*var-model=custom%2Fonline-shop/);
  await expect(open).toHaveAttribute('target', '_blank');
  await expect(page.getByRole('button', { name: 'Settings', exact: true })).toHaveCount(0);
  await expect(
    page.getByRole('navigation', { name: 'Breadcrumbs' }).getByRole('link', { name: 'Models', exact: true })
  ).toBeVisible();
  // The tabs, Graph first and selected without a parameter
  await expect(
    page.getByRole('tab').filter({ hasText: /^(Graph|Commitments|Maintenance|Alerts|Settings)$/ })
  ).toHaveText(['Graph', 'Commitments', 'Maintenance', 'Alerts', 'Settings']);
  await expect(page.getByRole('tab', { name: 'Graph', selected: true })).toBeVisible();
  await expect(page.getByTestId('model-graph')).toBeVisible();
});

test('the Commitments tab is the commitments, the Settings tab the model settings', async ({ gotoPage, page }) => {
  await gotoPage(`/models/${enc(model)}?tab=commitments`);
  const commitments = page.getByTestId('model-commitments');
  await expect(commitments.getByTestId('commitment-row').first()).toBeVisible();
  // The value column is "achieved / objective", the state in its color
  await expect(commitments.getByText('Healthy / objective')).toBeVisible();
  await expect(commitments.getByTestId('commitment-value').first()).toHaveText(/^([\d.]+|—) \/ [\d.]+$/);
  await expect(commitments.getByTestId('commitment-row').first().locator('span').nth(1)).toHaveCSS('color', /^rgb\(/);
  // No box of another tab's subject
  await expect(page.getByRole('heading', { name: 'Diagnostics', exact: true })).toHaveCount(0);
  await expect(page.getByTestId('model-facts')).toHaveCount(0);

  await page.getByRole('tab', { name: 'Settings' }).click();
  await expect(page).toHaveURL(/\?tab=settings$/);
  const settings = page.getByTestId('model-settings');
  await expect(settings.getByRole('heading', { name: 'Notifications', exact: true })).toBeVisible();
  await expect(settings.getByRole('heading', { name: 'Teams' })).toBeVisible();
  await expect(page.getByRole('heading', { name: 'Maintenance windows' })).toHaveCount(0);
  await page.getByRole('tab', { name: 'Graph' }).click();
  await expect(page).not.toHaveURL(/tab=/);
});

test('the Graph tab fits the graph, a pick shows its entity, Fit keeps it, the background goes back to the root', async ({
  gotoPage,
  page,
}) => {
  await gotoPage(`/models/${enc(model)}`);
  const graph = page.getByTestId('model-graph');
  const cards = graph.getByTestId('health-graph-card');
  await expect(cards.first()).toBeVisible();
  // Fitted: no card is drawn larger than natural size
  const scale = () => cards.first().evaluate((g) => (g as unknown as SVGGraphicsElement).getScreenCTM()!.a);
  expect(await scale()).toBeLessThanOrEqual(1.001);
  const fitted = await transformOf(page);
  const fittedScale = await scale();
  // Nothing picked: the lower part is the root entity, the model itself
  const pane = page.getByTestId('entity-tile');
  await expect(pane.getByTestId('entity-header').first()).toContainText('Online shop');
  // A click on a card picks it (in the address), and the tile shows it with every tab the dashboard has
  await cards.filter({ hasText: 'Checkout' }).first().click();
  await expect(page).toHaveURL(/entity=checkout/);
  await expect(pane.getByTestId('entity-header').first()).toContainText('Checkout');
  await expect(pane.getByRole('tab', { name: 'Timeline' })).toBeVisible();
  await expect(pane.getByRole('tab', { name: 'Signals' })).toBeVisible();
  await expect(pane.getByRole('tab', { name: 'Incidents' })).toBeVisible();
  // The pick moves the view (an ease of 350 ms) but doesn't zoom
  await expect.poll(() => transformOf(page)).not.toEqual(fitted);
  expect(Math.abs((await scale()) - fittedScale)).toBeLessThan(0.001);
  // Fit goes back to the fitted view and keeps the pick
  await page.getByLabel('Fit to panel').click();
  await expect.poll(() => transformOf(page)).toEqual(fitted);
  await expect(page).toHaveURL(/entity=checkout/);
  // A click on the empty background leaves the pick as it is
  const box = (await graph.locator('svg').first().boundingBox())!;
  await page.mouse.click(box.x + 20, box.y + box.height - 40);
  await expect(page).toHaveURL(/entity=checkout/);
  // The root card goes back to the root, every time
  for (let i = 0; i < 3; i++) {
    await graph.getByTestId('health-graph-card').filter({ hasText: 'Online shop' }).first().click();
    await expect(page).not.toHaveURL(/entity=/);
    await expect(pane.getByTestId('entity-header').first()).toContainText('Online shop');
    await graph.getByTestId('health-graph-card').filter({ hasText: 'Checkout' }).first().click();
    await expect(page).toHaveURL(/entity=checkout/);
    // the picked card again keeps the pick (and centers it again)
    await graph.getByTestId('health-graph-card').filter({ hasText: 'Checkout' }).first().click();
    await expect(page).toHaveURL(/entity=checkout/);
  }
  await graph.getByTestId('health-graph-card').filter({ hasText: 'Online shop' }).first().click();
  await expect(page).not.toHaveURL(/entity=/);
  await expect(pane.getByTestId('entity-header').first()).toContainText('Online shop');
});

test('a page opened on a pick (a link, a reload) opens fitted, with the pick shown', async ({ gotoPage, page }) => {
  await gotoPage(`/models/${enc(model)}`);
  await expect(page.getByTestId('health-graph-card').first()).toBeVisible();
  const fitted = await transformOf(page);
  await gotoPage(`/models/${enc(model)}?entity=checkout`);
  await expect(page.getByTestId('entity-tile').getByTestId('entity-header').first()).toContainText('Checkout');
  await expect(page.getByTestId('health-graph-card').first()).toBeVisible();
  await page.waitForTimeout(600);
  expect(await transformOf(page)).toEqual(fitted);
});

test('a context card opens that model with its entity picked, the breadcrumb shows the way, Back returns', async ({
  gotoPage,
  page,
}) => {
  await gotoPage(`/models/${enc('custom/gateway')}`);
  const nested = contextCard(page, /^Opens catalog-services/);
  await expect(nested.first()).toBeVisible();
  await nested.first().click();
  await expect(page).toHaveURL(
    /\/models\/custom%2Fcatalog-services\?entity=catalog-app&from=custom%2Fgateway%7ECatalog\+backend%7Ecatalog-backend$/
  );
  await expect(page.getByTestId('model-page-title')).toHaveText('catalog-services');
  await expect(page.getByTestId('entity-tile').getByTestId('entity-header').first()).toContainText('App service');
  const crumbs = page.getByRole('navigation', { name: 'Breadcrumbs' });
  // One crumb a step: the model's name, the card that led on is its tooltip, and it opens that model with the card picked
  await expect(crumbs).toContainText('gateway');
  await expect(crumbs).not.toContainText('Catalog backend');
  const step = crumbs.getByRole('link', { name: 'gateway' });
  await expect(step).toHaveAttribute('title', 'via Catalog backend');
  await expect(step).toHaveAttribute('href', /\/models\/custom%2Fgateway\?entity=catalog-backend$/);
  await page.goBack();
  await expect(page).toHaveURL(new RegExp(`/models/custom%2Fgateway$`));
  await expect(page.getByTestId('model-page-title')).toHaveText('gateway');
  // A model above leads back the same way
  const parent = contextCard(page, /^Opens (checkout|product-search|stock-lookup|storefront)/);
  await expect(parent.first()).toBeVisible();
});

test('a click on a context card fades the graph out with the view where it is, the next page fades in fitted, Back too', async ({
  gotoPage,
  page,
}) => {
  await gotoPage(`/models/${enc('custom/gateway')}`);
  const nested = contextCard(page, /^Opens catalog-services/);
  await expect(nested.first()).toBeVisible();
  const content = page.locator('[data-testid="model-graph"] svg > g').first();
  const opacity = () => content.evaluate((e) => Number(getComputedStyle(e).opacity));
  await expect.poll(opacity).toBe(1);
  const before = await transformOf(page);
  await nested.first().click();
  // The view does not move, and the content goes (the next page is on its way)
  expect(await transformOf(page)).toEqual(before);
  await expect(page).toHaveURL(/\/models\/custom%2Fcatalog-services\?entity=catalog-app/);
  // The next graph is at its fitted view with the entity picked, and fades in
  await expect.poll(opacity, { timeout: 5000 }).toBe(1);
  await expect(page.getByTestId('entity-tile').getByTestId('entity-header').first()).toContainText('App service');
  const fitted = await transformOf(page);
  await page.goBack();
  await expect(page).toHaveURL(/\/models\/custom%2Fgateway$/);
  await expect.poll(opacity, { timeout: 5000 }).toBe(1);
  expect(await transformOf(page)).toEqual(before);
  expect(fitted).not.toBeNull();
});

test('the breadcrumb is one crumb a step, two at most, and never cuts Models short', async ({ gotoPage, page }) => {
  const trail =
    'from=custom%2Ftestdata-states~Via+card~e1&from=custom%2Fsearch-services~Searches&from=custom%2Fgateway~G';
  for (const width of [1512, 1280]) {
    await page.setViewportSize({ width, height: 808 });
    await gotoPage(`/models/${enc('custom/catalog-services')}?${trail}`);
    const crumbs = page.getByRole('navigation', { name: 'Breadcrumbs' });
    await expect(page.getByTestId('model-page-title')).toHaveText('catalog-services');
    // the last two steps only: search-services and gateway (testdata-states is dropped)
    await expect(crumbs).toContainText('gateway');
    await expect(crumbs).toContainText('search-services');
    await expect(crumbs).not.toContainText('testdata-states');
    await expect(crumbs.getByRole('link', { name: 'Models', exact: true })).toBeVisible();
    // Models keeps its whole name
    const clipped = await crumbs
      .getByRole('link', { name: 'Models', exact: true })
      .evaluate((a) => a.scrollWidth > a.clientWidth + 1);
    expect(clipped).toBe(false);
  }
});

test('the graph has no floating model names, and an outline lights with the picked entity, not with the pointer', async ({
  gotoPage,
  page,
}) => {
  await gotoPage(`/models/${enc('custom/gateway')}`);
  const card = contextCard(page, /^Opens catalog-services/).first();
  await expect(card).toBeVisible();
  await expect(page.getByTestId('frame-label')).toHaveCount(0);
  await card.hover();
  await expect(page.locator('[data-highlight="true"]')).toHaveCount(0);
});

test("a model with models above still shows its root's pane under the graph when nothing is picked", async ({
  gotoPage,
  page,
}) => {
  await gotoPage(`/models/${enc('custom/stock-lookup')}`);
  await expect(contextCard(page, /^Opens /).first()).toBeVisible();
  await expect(page.getByTestId('entity-tile').getByTestId('entity-header').first()).toContainText('Stock lookup');
});

test('the Context button hides the other models and shows them again, with their frames', async ({
  gotoPage,
  page,
}) => {
  await gotoPage(`/models/${enc('custom/commitments')}`);
  const context = page.getByTestId('graph-context');
  await expect(contextCard(page, /^Opens /).first()).toBeVisible();
  // This model's outline is solid; each other model has its own dashed outline
  await expect(page.getByTestId('model-frame')).toHaveCount(1);
  await expect(page.getByTestId('nested-frame').first()).toBeAttached();
  await expect(page.getByTestId('frame-label')).toHaveCount(0);
  await context.click();
  await expect(contextCard(page, /^Opens /)).toHaveCount(0);
  await expect(page.getByTestId('nested-frame')).toHaveCount(0);
  await context.click();
  await expect(contextCard(page, /^Opens /).first()).toBeVisible();
});

test('the Alerts tab has Firing and History, filters, and a row opens the alert drawer over the page', async ({
  gotoPage,
  page,
}) => {
  await gotoPage(`/models/${states}?tab=alerts`);
  await expect(page.getByTestId('alert-list-header').getByText('Firing for')).toBeVisible();
  // The list is this model's: no Model column
  await expect(page.getByTestId('alert-list-header').getByText('Model', { exact: true })).toHaveCount(0);
  const rows = page.getByTestId('alert-row');
  await expect(rows.first()).toBeVisible();
  const all = await rows.count();
  // History: the last 24 hours, with a Resolved column
  await page.getByRole('radio', { name: 'History' }).click();
  await expect(page).toHaveURL(/alertView=history/);
  await expect(page.getByTestId('alert-list-header').getByText('Resolved')).toBeVisible();
  await expect(rows.first()).toBeVisible();
  await page.getByRole('radio', { name: 'Firing' }).click();
  await expect(page).not.toHaveURL(/alertView/);
  // The Entity filter narrows the list
  await expect(rows).toHaveCount(all);
  await page.getByRole('button', { name: /^Filters/ }).click();
  await page.getByRole('combobox', { name: 'Entity', exact: true }).click();
  await page.getByRole('option').nth(1).click();
  await expect(page).toHaveURL(/alertEntity=/);
  await expect(rows).toHaveCount(1);
  // A row opens the alert's drawer over the page; Esc closes it
  await rows.first().click();
  const alert = page.getByRole('dialog', { name: /Sev\d/ });
  await expect(alert.getByText('Timeline', { exact: true }).first()).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(alert).toHaveCount(0);
  await expect(page.getByRole('tab', { name: 'Alerts', selected: true })).toBeVisible();
  await expect(page).toHaveURL(/tab=alerts/);
});

test('the Alerts tab fits the page, and leaving it drops every one of its parameters', async ({ gotoPage, page }) => {
  await gotoPage(`/models/${states}?tab=alerts`);
  await expect(page.getByTestId('alert-row').first()).toBeVisible();
  // Every column is inside the page: no sideways overflow, and the headers don't overlap
  const fits = await page.getByTestId('alert-list').evaluate((el) => el.scrollWidth <= el.clientWidth);
  expect(fits).toBe(true);
  const head = page.getByTestId('alert-list-header');
  const entity = await head.getByText('Entity', { exact: true }).boundingBox();
  const fired = await head.getByText('Fired', { exact: true }).boundingBox();
  expect(entity!.x + entity!.width).toBeLessThanOrEqual(fired!.x);
  await page.getByRole('radio', { name: 'History' }).click();
  await page.getByRole('textbox', { name: 'Search' }).fill('a');
  await expect(page).toHaveURL(/alertQ=a/);
  await page.getByRole('tab', { name: 'Commitments' }).click();
  await expect(page).not.toHaveURL(/alertQ|alertView|alertSeverity|alertEntity/);
});

test('Schedule maintenance on the Maintenance tab starts with the model, and the new window shows in its list', async ({
  gotoPage,
  page,
}) => {
  test.setTimeout(150_000);
  const reason = `e2e-page-maint-${stamp()}`;
  const resource = '/api/plugins/azxmod-healthmodels-app/resources/maintenance';
  await gotoPage(`/models/${enc(model)}?tab=maintenance`);
  await page.getByTestId('model-maintenance').getByRole('button', { name: 'Schedule maintenance' }).click();
  // The drawer, with the model as the first target
  const form = page.getByRole('dialog');
  await expect(form.getByText('Schedule maintenance').first()).toBeVisible();
  await expect(form.getByTestId('maintenance-target').first()).toContainText('online-shop');
  await form.getByPlaceholder('Database upgrade').fill(reason);
  await form.getByPlaceholder('Why the work is needed').fill('e2e');
  try {
    await form.getByRole('button', { name: 'Schedule', exact: true }).click();
    // The form closes, and the window is in the model's list at once
    await expect(page.getByRole('dialog')).toHaveCount(0);
    const section = page.getByTestId('model-maintenance');
    await expect(section.getByTestId('window-row').filter({ hasText: reason })).toBeVisible();
  } finally {
    const { windows } = await (await page.request.get(resource)).json();
    for (const w of windows ?? []) {
      if (String(w.name ?? '') === reason) {
        await page.request.delete(`${resource}/${w.id}`).catch(() => undefined);
      }
    }
  }
});

test("a window of two models is shown on each one's page, and Remove from this window leaves it for the other", async ({
  gotoPage,
  page,
}) => {
  test.setTimeout(150_000);
  const name = `e2e-page-remove-${stamp()}`;
  const resource = '/api/plugins/azxmod-healthmodels-app/resources/maintenance';
  const start = new Date(Date.now() + 2 * 3600_000).toISOString();
  const r = await page.request.post(resource, {
    data: {
      name,
      targets: [{ modelId: model }, { modelId: 'custom/testdata-demo' }],
      start,
      duration: '30m',
      reason: 'e2e',
    },
  });
  expect(r.ok(), await r.text()).toBeTruthy();
  const w = await r.json();
  try {
    await gotoPage(`/models/${enc(model)}?tab=maintenance`);
    const row = page.getByTestId('model-maintenance').getByTestId('window-row').filter({ hasText: name });
    await expect(row).toBeVisible();
    // A window of several models has Edit and Remove from this window, no Delete
    await expect(row.getByRole('button', { name: 'Edit' })).toBeVisible();
    await expect(row.getByRole('button', { name: 'Delete' })).toHaveCount(0);
    await row.getByRole('button', { name: /Remove online-shop from this window/ }).click();
    await expect(row).toHaveCount(0);
    const { windows } = await (await page.request.get(resource)).json();
    const kept = windows.find((x: { id: string }) => x.id === w.id);
    expect(kept.targets.map((t: { modelId: string }) => t.modelId)).toEqual(['custom/testdata-demo']);
  } finally {
    await page.request.delete(`${resource}/${w.id}`).catch(() => undefined);
  }
});

test('an unsaved edit on Settings is still there after another tab and back, and leaving asks', async ({
  gotoPage,
  page,
}) => {
  await gotoPage(`/models/${enc('custom/testdata-demo')}?tab=settings`);
  const settings = page.getByTestId('model-settings');
  const sw = settings.getByRole('switch', { name: 'Post alert cards' });
  await expect(sw).toBeVisible();
  const before = await sw.isChecked();
  await flipPostCards(settings);
  await expect(sw).toBeChecked({ checked: !before });
  await page.getByRole('tab', { name: 'Commitments' }).click();
  await expect(page.getByTestId('model-commitments')).toBeVisible();
  await expect(sw).toBeHidden();
  await page.getByRole('tab', { name: 'Settings' }).click();
  await expect(sw).toBeChecked({ checked: !before });
  // Leaving the page asks, and Keep editing keeps it
  await page
    .getByRole('navigation', { name: 'Breadcrumbs' })
    .getByRole('link', { name: 'Models', exact: true })
    .click();
  await expect(page.getByRole('dialog', { name: 'Unsaved changes' })).toBeVisible();
  await page.getByRole('button', { name: 'Keep editing' }).click();
  await expect(sw).toBeChecked({ checked: !before });
});

test('a row has no cog, and the Commitments column is gone from the lists', async ({ gotoPage, page }) => {
  for (const path of ['', '/models']) {
    await gotoPage(path);
    await expect(page.getByTestId('model-row').first()).toBeVisible();
    await expect(page.locator('[aria-label^="Model settings of"]')).toHaveCount(0);
    await expect(page.getByTestId('model-list-header').getByText('Commitments')).toHaveCount(0);
  }
});

test('the state in a row is in its state color', async ({ gotoPage, page }) => {
  await gotoPage('/models');
  const colors: Record<string, string> = {
    Healthy: 'rgb(115, 191, 105)',
    Degraded: 'rgb(255, 191, 0)',
    Unhealthy: 'rgb(242, 73, 92)',
    Unknown: 'rgb(142, 142, 142)',
  };
  const text = page.getByTestId('model-row').filter({ hasText: 'testdata-states' }).getByTestId('row-state-text');
  await expect(text).toContainText('Unhealthy');
  await expect(text.locator('span').first()).toHaveCSS('color', colors.Unhealthy);
});

test('a click on a row of the Commitments page and of Models opens the model on its Graph', async ({
  gotoPage,
  page,
}) => {
  await gotoPage('');
  await page.getByRole('link', { name: 'Open online-shop', exact: true }).click({ position: { x: 40, y: 20 } });
  await expect(page).toHaveURL(new RegExp(`/models/${enc(model)}$`));
  await expect(page.getByTestId('model-graph')).toBeVisible();
  await gotoPage('/models');
  await page.getByRole('link', { name: 'Open online-shop', exact: true }).click({ position: { x: 40, y: 20 } });
  await expect(page).toHaveURL(new RegExp(`/models/${enc(model)}$`));
  await expect(page.getByTestId('model-graph')).toBeVisible();
});

test('a context click with unsaved settings asks first; Keep editing leaves the graph as it was', async ({
  gotoPage,
  page,
}) => {
  await gotoPage(`/models/${enc('custom/gateway')}?tab=settings`);
  await flipPostCards(page.getByTestId('model-settings'));
  await page.getByRole('tab', { name: 'Graph', exact: true }).click();
  const graph = page.getByTestId('model-graph');
  const nested = contextCard(page, /^Opens catalog-services/);
  await expect(nested.first()).toBeVisible();
  const before = await transformOf(page);
  await nested.first().click();
  await expect(page.getByRole('dialog', { name: 'Unsaved changes' })).toBeVisible();
  await page.getByRole('button', { name: 'Keep editing' }).click();
  // Still on this model, the view where it was and the graph faded back in
  await expect
    .poll(() =>
      graph
        .locator('svg > g')
        .first()
        .evaluate((e) => Number(getComputedStyle(e).opacity))
    )
    .toBe(1);
  await expect(page).toHaveURL(/\/models\/custom%2Fgateway/);
  await expect.poll(() => transformOf(page)).toEqual(before);
  const faded = await graph
    .getByTestId('health-graph-card')
    .evaluateAll((els) => els.filter((e) => Number(getComputedStyle(e).opacity) < 0.2).length);
  expect(faded).toBe(0);
});

test("a picked nested entity lights its group's outline on the page, and the model's own outline stays solid", async ({
  gotoPage,
  page,
}) => {
  await gotoPage(`/models/${enc('custom/storefront')}`);
  await expect(page.getByTestId('model-frame')).toHaveCount(1);
  await expect(page.getByTestId('picked-frame')).toHaveCount(0);
  await gotoPage(`/models/${enc('custom/storefront')}?entity=gateway%7Cgateway-lookup`);
  await expect(page.getByTestId('picked-frame')).toHaveCount(1);
  await expect(page.getByTestId('model-frame')).toHaveCount(1);
  await expect(page.getByTestId('outline-tag')).toHaveCount(0);
});
