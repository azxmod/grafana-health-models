import { test, expect } from './fixtures';

// Every way into the Schedule maintenance form opens it: the model page's button, the
// Maintenance page's button and the link that opens it filled in (the graph's entity drawer is in maintenance.spec.ts)

const model = 'custom/online-shop';

test("the model page's Schedule maintenance button opens the form with the model as the first target", async ({
  gotoPage,
  page,
}) => {
  await gotoPage(`/models/${encodeURIComponent(model)}?tab=maintenance`);
  // The button is the Maintenance tab's
  const box = page.getByTestId('model-maintenance');
  await expect(box.getByRole('button', { name: 'Schedule maintenance' })).toBeVisible();
  await box.getByRole('button', { name: 'Schedule maintenance' }).click();
  const form = page.getByRole('dialog');
  await expect(page.getByRole('dialog', { includeHidden: true })).toHaveCount(1);
  const first = form.getByTestId('maintenance-target').first();
  await expect(first).toContainText('online-shop');
  await expect(first).toContainText('Model');
  await form.getByRole('button', { name: 'Cancel' }).click();
  await expect(page.getByRole('dialog')).toHaveCount(0);
});

test("the Maintenance page's button opens the form without a target: Select targets chooses them", async ({
  gotoPage,
  page,
}) => {
  await gotoPage('/maintenance');
  await page.getByRole('button', { name: 'Schedule maintenance', exact: true }).click();
  const form = page.getByRole('dialog');
  await expect(form.getByText(/No target yet/)).toBeVisible();
  await expect(form.getByTestId('maintenance-target')).toHaveCount(0);
  await expect(form.getByRole('button', { name: 'Select targets' })).toBeVisible();
  await form.getByRole('button', { name: 'Cancel' }).click();
  await expect(page.getByRole('dialog')).toHaveCount(0);
});

test('the schedule link opens the form for its model, as the model page does', async ({ gotoPage, page }) => {
  await gotoPage(`/maintenance?schedule=1&model=${encodeURIComponent(model)}`);
  const form = page.getByRole('dialog');
  await expect(form.getByTestId('maintenance-target').first()).toContainText('online-shop');
});
