import { test, expect } from './fixtures';

// Every model row (Commitments, Models, Favorites) has a link to the model's dashboard, the same icon as the drawer's
// Open in dashboard: a real link, which doesn't open the model page. The alert rows have none (their drawer links to the model).

test('the dashboard link of a model row is at the same x on Commitments and Models', async ({ gotoPage, page }) => {
  await page.setViewportSize({ width: 1400, height: 900 });
  const xs: Record<string, number[]> = { link: [] };
  for (const path of ['/', '/models']) {
    await gotoPage(path);
    const row = page.getByTestId('model-row').filter({ hasText: 'online-shop' });
    const link = row.getByTestId('row-dashboard-link');
    await expect(link).toBeVisible();
    await expect(link).toHaveAttribute('href', /\/d\/azxmod-healthmodels-model\?.*var-model=custom%2Fonline-shop/);
    xs.link.push((await link.boundingBox())!.x);
  }
  expect(Math.abs(xs.link[0] - xs.link[1])).toBeLessThanOrEqual(1);
});

test('the dashboard link goes to the dashboard and does not open the model page', async ({ gotoPage, page }) => {
  await gotoPage('/models');
  await page.getByTestId('model-row').filter({ hasText: 'online-shop' }).getByTestId('row-dashboard-link').click();
  await expect(page).toHaveURL(/\/d\/azxmod-healthmodels-model/);
});

test('the alert rows have no link to the dashboard', async ({ gotoPage, page }) => {
  await gotoPage('/alerts');
  await expect(page.getByTestId('alert-list')).toBeVisible();
  await expect(page.getByTestId('alert-dashboard-link')).toHaveCount(0);
});
