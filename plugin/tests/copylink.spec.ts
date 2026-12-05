import { test, expect } from './fixtures';

// The model page's Copy link: a Grafana short link to the view, opened on its own (no trail)

const enc = encodeURIComponent;

test('Copy link copies a short link that opens the same model, tab and view', async ({ gotoPage, page }) => {
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
  await gotoPage(`/models/${enc('custom/online-shop')}?tab=alerts&alertView=history`);
  const copy = page.getByTestId('model-copy-link');
  await expect(copy).toHaveText('Copy link');
  await copy.click();
  await expect(copy).toHaveText('Copied');
  const link = await page.evaluate(() => navigator.clipboard.readText());
  expect(link).toMatch(/\/goto\/s[a-z0-9]+/);
  await page.goto(link);
  await expect(page).toHaveURL(/models\/custom%2Fonline-shop\?.*tab=alerts.*alertView=history/);
  await expect(page.getByTestId('model-page-title')).toHaveText('online-shop');
  await expect(page.getByRole('tab', { name: 'Alerts', selected: true })).toBeVisible();
  await expect(page.getByTestId('model-copy-link')).toHaveText('Copy link');
});
