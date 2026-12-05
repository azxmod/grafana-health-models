import { test, expect } from './fixtures';

// The zoom set with the buttons stays through a pick; Fit (Reset zoom while one is set) gives the view back.
// A custom model only (no Azure).

const URL = '/d/azxmod-healthmodels-model/health-model?var-model=custom%2Fonline-shop&kiosk';
const EASE_MS = 600;

test('a zoom set with the buttons stays when a card is clicked; Reset zoom hands the view back', async ({ page }) => {
  await page.goto(URL);
  const scale = async () => {
    const t = await page
      .getByTestId('health-graph-card')
      .first()
      .evaluate((el) => el.parentElement!.getAttribute('transform') ?? '');
    return Number(/scale\(([\d.]+)\)/.exec(t)?.[1]);
  };
  await expect(page.getByTestId('health-graph-card').first()).toBeVisible();
  await expect(page.getByLabel('Fit to panel')).toBeVisible();
  await page.getByLabel('Zoom in (or Ctrl/⌘ + scroll)').click();
  await page.getByLabel('Zoom in (or Ctrl/⌘ + scroll)').click();
  await expect(page.getByLabel('Reset zoom')).toBeVisible();
  await page.waitForTimeout(EASE_MS);
  const k = await scale();
  await page.getByTestId('health-graph-card').filter({ hasText: 'Checkout' }).first().dispatchEvent('click');
  await expect(page).toHaveURL(/var-entity=checkout/);
  await page.waitForTimeout(EASE_MS);
  expect(await scale()).toBeCloseTo(k, 3);
  await page.getByLabel('Reset zoom').click();
  await page.waitForTimeout(EASE_MS);
  await expect(page.getByLabel('Fit to panel')).toBeVisible();
  expect(Math.abs((await scale()) - k)).toBeGreaterThan(0.01);
});
