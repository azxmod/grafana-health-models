import pluginJson from '../src/plugin.json';
import { test, expect, sharedState } from './fixtures';

// Reads the models' owners, which other files change: runs alone among the files that do (see sharedState)
sharedState();

// The Diagnostics page lists what AzX Health Models sees. A model without an owner is a line on a fresh Grafana: the
// custom demo model testdata-states has none (no spec gives it one).
const model = 'custom/testdata-states';
const noOwner = 'The model has no owner';

test('the page lists the lines, and the Area switch and Model filter narrow them with Clear', async ({
  gotoPage,
  page,
}) => {
  await gotoPage('/diagnostics');
  await expect(page.getByRole('heading', { level: 1, name: 'Diagnostics', exact: true })).toBeVisible();
  // The database is set up: no banner (a Grafana without one has no spec; it would break the others)
  await expect(page.getByTestId('no-database-banner')).toHaveCount(0);
  // Its own tabs, no page tabs: it is a menu entry like Settings
  await expect(page.getByRole('tab')).toHaveText(['Diagnostics', 'Rendering']);
  const rows = page.getByTestId('diagnostic-row');
  const mine = rows.filter({ hasText: noOwner }).filter({ hasText: 'testdata-states' });
  await expect(mine).toHaveCount(1);
  await expect(mine.getByRole('link', { name: /Open settings/ })).toHaveAttribute(
    'href',
    new RegExp(`models/${encodeURIComponent(model)}\\?tab=settings$`)
  );
  const clear = page.getByRole('button', { name: 'Clear filters' });
  await expect(clear).toBeDisabled();

  // Area: the Plugin lines are none on a healthy Grafana, so the list says so
  await page.getByRole('radio', { name: 'Plugin', exact: true }).click({ force: true });
  await expect(page).toHaveURL(/diagnostics\?area=plugin$/);
  await expect(rows.filter({ hasText: noOwner })).toHaveCount(0);
  await expect(clear).toBeEnabled();
  await clear.click();
  await expect(page).toHaveURL(/diagnostics$/);
  await expect(mine).toHaveCount(1);

  // Model: only that model's lines
  await page.getByRole('combobox', { name: 'Model' }).fill('testdata-states');
  await page.getByRole('option', { name: 'testdata-states', exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`diagnostics\\?model=${encodeURIComponent(model)}$`));
  await expect(rows.filter({ hasText: 'testdata-demo' })).toHaveCount(0);
  await expect(mine).toHaveCount(1);
});

test('the URL filters, and the resource answers one model', async ({ gotoPage, page, request }) => {
  await gotoPage(`/diagnostics?area=models&model=${encodeURIComponent(model)}`);
  const rows = page.getByTestId('diagnostic-row');
  await expect(rows.filter({ hasText: noOwner })).toHaveCount(1);
  await expect(rows.filter({ hasText: 'testdata-demo' })).toHaveCount(0);

  const r = await request.get(`/api/plugins/${pluginJson.id}/resources/diagnostics?model=${encodeURIComponent(model)}`);
  expect(r.ok()).toBeTruthy();
  const body = await r.json();
  expect(body.flapChanges).toBeGreaterThanOrEqual(2);
  expect(body.lines.length).toBeGreaterThan(0);
  for (const l of body.lines) {
    expect(['models', 'entities']).toContain(l.area);
    expect(l.model).toBe(model);
  }
});

test('the Observability landing page has a card for Settings and for Diagnostics', async ({ page }) => {
  await page.goto('/observability');
  const card = (title: string) => page.getByRole('link', { name: new RegExp(`^${title}`) });
  await expect(card('AzX Health Models: Settings')).toBeVisible();
  await expect(card('AzX Health Models: Diagnostics')).toBeVisible();
  await card('AzX Health Models: Diagnostics').click();
  await expect(page).toHaveURL(/\/a\/azxmod-healthmodels-app\/diagnostics(\?|$)/);
});

test('the Rendering tab lists the images drawn: the last hour in a sentence, a row each, and Failures only', async ({
  gotoPage,
  page,
}) => {
  const records = Array.from({ length: 3 }, (_, i) => ({
    at: new Date(Date.now() - i * 60_000).toISOString(),
    model: 'custom/testdata-demo',
    entity: 'random-walk',
    theme: i === 1 ? 'light' : 'dark',
    outcome: i === 1 ? 'error' : 'ok',
    durationSeconds: i === 1 ? 0.09 : 0.06,
    bytes: i === 1 ? 0 : 61000,
    error: i === 1 ? 'uploading: the storage is unreachable' : undefined,
  }));
  await page.route('**/resources/rendering/stats', (route) =>
    route.fulfill({
      json: { renders: 3, lastHour: 2, medianSeconds: 0.06, p95Seconds: 0.06, failures: [records[1]], recent: records },
    })
  );
  await gotoPage('/diagnostics?tab=rendering');
  await expect(page.getByRole('tab', { name: 'Rendering', selected: true })).toBeVisible();
  await expect(page.getByTestId('images-summary')).toContainText(
    '2 images · median 60 ms · 95th percentile 60 ms · 1 failed or canceled'
  );
  const rows = page.getByTestId('image-row');
  await expect(rows).toHaveCount(3);
  await expect(rows.first()).toContainText('random-walk');
  await page.getByLabel('Failures only').click({ force: true });
  await expect(rows).toHaveCount(1);
  await expect(rows).toContainText('the storage is unreachable');
});
