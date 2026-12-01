import { test, expect } from './fixtures';

// The Timeline opens rows that nest another model's entity: custom/portal's Identity provider nests the storefront's
// App service. Custom models only (no Azure).

const MODEL = encodeURIComponent('custom/portal');

test('the entity details Timeline opens Identity provider into the nested entity signals', async ({ page }) => {
  await page.goto(`/d/azxmod-healthmodels-model/health-model?var-model=${MODEL}&var-entity=sign-in&kiosk`);
  const content = page.getByTestId('entity-tab-content-timeline');
  await expect(content.getByText('Dependencies', { exact: true })).toBeVisible();
  // Closed until opened
  await expect(content.getByText('Error rate', { exact: true })).toHaveCount(0);
  await content.getByRole('button', { name: 'Expand Identity provider' }).click();
  await expect(content.getByText('Error rate', { exact: true })).toBeVisible();
  await expect(content.getByText('p95 latency', { exact: true })).toBeVisible();
  // Closing hides them again
  await content.getByRole('button', { name: 'Collapse Identity provider' }).click();
  await expect(content.getByText('Error rate', { exact: true })).toHaveCount(0);
});

test('the model page Graph tab Timeline does the same', async ({ gotoPage, page }) => {
  await gotoPage(`/models/${MODEL}?entity=sign-in`);
  const content = page.getByTestId('entity-tab-content-timeline');
  await content.getByRole('button', { name: 'Expand Identity provider' }).click();
  await expect(content.getByText('Error rate', { exact: true })).toBeVisible();
});

test("the dashboard's Timeline opens its Identity provider rows", async ({ page }) => {
  await page.goto(`/d/azxmod-healthmodels-model/health-model?var-model=${MODEL}&kiosk`);
  const arrows = page.getByRole('button', { name: 'Expand Identity provider' });
  await expect(arrows.first()).toBeVisible();
  // The panel that has the row
  const panel = page.locator('[data-viz-panel-key]').filter({ has: arrows.first() });
  await arrows.first().click();
  await expect(panel.getByText('Error rate', { exact: true })).toBeVisible();
  await expect(panel.getByRole('button', { name: 'Collapse Identity provider' })).toHaveCount(1);
});
