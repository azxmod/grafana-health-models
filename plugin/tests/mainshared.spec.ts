import type { Page } from '@playwright/test';
import { test, expect } from './fixtures';

// Main and shared models, worked out from the references among the custom models (stack/models/custom/): commitments,
// online-shop, portal, azure-nesting and the testdata models are referenced by none (main); storefront and gateway are
// referenced by several models (shared); chat is referenced by one only (commitments).

const row = (page: Page, name: string) =>
  page.getByTestId('model-row').filter({ has: page.getByTestId('row-name').getByText(name, { exact: true }) });

test('the Models page opens on All, which lists every model, and a shared model says how many models it is nested in', async ({
  gotoPage,
  page,
}) => {
  await gotoPage('/models');
  await expect(page.getByRole('radio', { name: 'All' })).toBeChecked();
  await expect(page.getByRole('radio', { name: 'Commitments' })).toHaveCount(0);
  await expect(row(page, 'commitments')).toBeVisible();
  await expect(row(page, 'online-shop')).toBeVisible();

  // Every model, the shared one with its count and the names that use it
  await expect(row(page, 'storefront')).toBeVisible();
  await expect(row(page, 'storefront').getByTestId('row-nested-in')).toHaveText(/nested in 5/);
  await expect(row(page, 'chat').getByTestId('row-nested-in')).toHaveText(/nested in 1/);
  await expect(row(page, 'commitments').getByTestId('row-nested-in')).toHaveCount(0);
  await row(page, 'storefront').getByTestId('row-nested-in').hover();
  await expect(page.getByText(/chat, checkout/)).toBeVisible();

  // Favorites is an address; All has none
  await page.getByRole('radio', { name: 'Favorites' }).click({ force: true });
  await expect(page).toHaveURL(/tab=favorites/);
  await gotoPage('/models');
  await expect(page.getByRole('radio', { name: 'All' })).toBeChecked();
});

test('a shared model has the Nested in chip, a main model none', async ({ gotoPage, page }) => {
  await gotoPage(`/models/${encodeURIComponent('custom/storefront')}`);
  const chip = page.getByTestId('nested-in-chip');
  await expect(chip).toHaveText(/Nested in 5/);
  await chip.click();
  await page.getByRole('menuitem', { name: /checkout/ }).click();
  await expect(page).toHaveURL(/\/models\/custom%2Fcheckout\?entity=/);
  await gotoPage(`/models/${encodeURIComponent('custom/commitments')}`);
  await expect(page.getByTestId('model-page-title')).toHaveText('commitments');
  await expect(page.getByTestId('nested-in-chip')).toHaveCount(0);
});
