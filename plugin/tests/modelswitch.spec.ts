import { test, expect } from './fixtures';

// Switching the model on the Health model dashboard never shows Grafana's "Cannot visualize data" in a panel while
// the next model is read: the panels show their loading state. Custom models only (no Azure).

const URL = '/d/azxmod-healthmodels-model/health-model?var-model=custom%2Fonline-shop';

test('switching the model shows no "Cannot visualize data" while it reads', async ({ page }) => {
  await page.goto(URL);
  await expect(page.getByTestId('health-graph-card').first()).toBeVisible();
  await page.evaluate(() => {
    const w = window as unknown as { __cannot: number };
    w.__cannot = 0;
    const check = () => {
      if (document.body.innerText.includes('Cannot visualize data')) {
        w.__cannot++;
      }
    };
    new MutationObserver(check).observe(document.body, { childList: true, subtree: true, characterData: true });
  });
  const picker = page.getByTestId('data-testid Dashboard template variables submenu Label Health model');
  for (const [name, card] of [
    ['portal', 'Portal'],
    ['online-shop', 'Online shop'],
    ['testdata-demo', 'Testdata demo'],
  ]) {
    await picker.locator('xpath=following::input[1]').click();
    await page.getByRole('option', { name, exact: true }).click();
    await expect(page.getByTestId('health-graph-card').filter({ hasText: card }).first()).toBeVisible();
  }
  expect(await page.evaluate(() => (window as unknown as { __cannot: number }).__cannot)).toBe(0);
});
