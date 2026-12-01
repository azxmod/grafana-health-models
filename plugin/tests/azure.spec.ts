import { test, expect } from './fixtures';

// The one spec that reads Azure: the Azure test model (example-shop, stack/models/azure) is on the Models page. The other specs use
// the custom models only, so the suite runs on a Grafana without Azure (CI's). Run it with E2E_AZURE=1 against a
// Grafana whose datasource signs in to the tenant of the test model.
test.skip(!process.env.E2E_AZURE, 'set E2E_AZURE=1 to read the Azure test model example-shop');

test('the Azure test model example-shop is on the Models page', async ({ gotoPage, page }) => {
  // Azure answers last: the page shows its rows once every source has
  test.setTimeout(90_000);
  await gotoPage('/models');
  const row = page
    .getByTestId('all-models-box')
    .getByTestId('model-row')
    .filter({ hasText: /^example-shop(?!-)/ });
  await expect(row.first()).toBeVisible({ timeout: 60_000 });
  await expect(row.first().getByTestId('row-state-text')).toContainText(/Healthy|Degraded|Unhealthy|Unknown/);
});
