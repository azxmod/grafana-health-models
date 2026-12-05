import { test, expect } from './fixtures';

// After a browser refresh the Health model picker names the model at once, also while the model list is still being
// read: the variable answers from the browser's copy of the last list instead of showing the ID from the address.

test('the Health model picker shows the name, not the ID, while the list loads', async ({ page }) => {
  const url = '/d/azxmod-healthmodels-model/health-model?var-model=custom%2Fonline-shop';
  const picker = page.locator('[data-testid*="Variable Value DropDown value link text"]').first();
  await page.goto(url);
  await expect(picker).toHaveText('online-shop', { timeout: 30_000 });

  // The model list now takes 4 s to arrive
  await page.route('**/api/ds/query*', async (route) => {
    if ((route.request().postData() ?? '').includes('"modelList"')) {
      await new Promise((r) => setTimeout(r, 4000));
    }
    await route.continue();
  });
  await page.reload();
  await expect(picker).toBeVisible({ timeout: 3000 });
  await expect(picker).toHaveText('online-shop', { timeout: 1500 });
  await expect(picker).not.toContainText('custom/');
});

test('a copy without the model in the address is not used: the picker ends on that model', async ({ page }) => {
  const picker = page.locator('[data-testid*="Variable Value DropDown value link text"]').first();
  await page.goto('/d/azxmod-healthmodels-model/health-model?var-model=custom%2Fonline-shop');
  await expect(picker).toHaveText('online-shop', { timeout: 30_000 });

  // The browser's copy of the list loses a model, as when that model is new
  await page.evaluate(() => {
    for (const key of Object.keys(window.localStorage).filter((k) => k.startsWith('azxmod-healthmodels-model-list:'))) {
      const frames = JSON.parse(window.localStorage.getItem(key)!);
      for (const f of frames) {
        const names = f.schema.fields.map((x: { name: string }) => x.name);
        const drop = f.data.values[names.indexOf('value')].indexOf('custom/testdata-demo');
        f.data.values.forEach((col: unknown[]) => col.splice(drop, 1));
      }
      window.localStorage.setItem(key, JSON.stringify(frames));
    }
  });
  await page.goto('/d/azxmod-healthmodels-model/health-model?var-model=custom%2Ftestdata-demo');
  await expect(picker).toHaveText('testdata-demo', { timeout: 30_000 });
  await page.waitForTimeout(1500);
  await expect(picker).toHaveText('testdata-demo');
});
