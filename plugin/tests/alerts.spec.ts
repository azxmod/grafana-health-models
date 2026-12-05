import { test, expect, openFilters } from './fixtures';

// The Alerts page: Firing (the default) and History tabs, the filters, and a click on a row opens the alert's drawer

test('the Alerts page lists the alerts firing now, most severe first, with a Severity filter', async ({
  gotoPage,
  page,
}) => {
  await gotoPage('/alerts');
  await expect(page.getByRole('radiogroup', { name: 'View' }).getByRole('radio')).toHaveCount(3);
  await expect(page.getByRole('tab', { name: 'Alerts', selected: true })).toBeVisible();
  // testdata-states always fires (its two commitments: Sev1 and Sev2)
  const list = page.getByTestId('alert-list');
  await expect(list.getByTestId('alert-row').first()).toBeVisible();
  const header = page.getByTestId('alert-list-header');
  for (const name of ['Severity', 'Status', 'Model', 'Entity', 'Fired', 'Firing for']) {
    await expect(header.getByText(name, { exact: true })).toBeVisible();
  }
  // Only the entities that define alerts alert: the root has none, so its alert is not listed, only the commitments'
  await expect(list.getByTestId('alert-row').getByText('Always unhealthy', { exact: true }).first()).toBeVisible();
  await expect(list.getByTestId('alert-row').getByText('TestData states', { exact: true })).toHaveCount(0);
  await expect(page.getByRole('combobox', { name: 'Team', exact: true })).toBeVisible();
  await openFilters(page);
  for (const filter of ['Severity', 'Model', 'Entity']) {
    await expect(page.getByRole('combobox', { name: filter, exact: true })).toBeVisible();
  }
  // The most severe first (the alerts are read again while a model's count changes: look until it settles)
  const severityCells = list.locator('[data-testid="alert-row"] [data-col="severity"]');
  await expect(async () => {
    const severities = await severityCells.allTextContents();
    expect(severities.length).toBeGreaterThan(0);
    expect(severities).toEqual([...severities].sort());
  }).toPass();
  // The Severity filter keeps one severity
  await openFilters(page);
  await page.getByRole('combobox', { name: 'Severity', exact: true }).click();
  await page.getByRole('option', { name: 'Sev2', exact: true }).click();
  await page.keyboard.press('Escape');
  await expect(async () => {
    const texts = await severityCells.allTextContents();
    expect(texts.length).toBeGreaterThan(0);
    for (const text of texts) {
      expect(text).toBe('Sev2');
    }
  }).toPass();
});

test('a row opens the alert drawer, with the model one link away, on the Alerts page', async ({ gotoPage, page }) => {
  await gotoPage('/alerts');
  await page
    .getByTestId('alert-row')
    .filter({ hasText: 'testdata-states' })
    .first()
    .getByRole('link', { name: /^Open testdata-states(?! dashboard)/ })
    .click();
  await expect(page).toHaveURL(/\/alerts\?alert=custom%2Ftestdata-states%7C/);
  const drawer = page.getByRole('dialog');
  await expect(drawer.getByRole('heading').first()).toBeVisible();
  await expect(drawer.getByRole('link', { name: 'Open in dashboard' })).toBeVisible();
  // The model link opens the model's page, on its Graph
  await drawer.getByRole('link', { name: 'testdata-states' }).first().click();
  // (with the alert's entity picked, unless it is the model's root)
  await expect(page).toHaveURL(/\/models\/custom%2Ftestdata-states(\?entity=[^&]+)?$/);
  await expect(page.getByRole('tab', { name: 'Graph', selected: true })).toBeVisible();
  await expect(page.getByRole('tab', { name: 'Alerts' })).toBeVisible();
});

test('the History tab lists the alerts of the time range, firing or resolved', async ({ gotoPage, page }) => {
  await gotoPage('/alerts?tab=history');
  await expect(page.getByRole('radio', { name: 'History' })).toBeChecked();
  await expect(page.getByTestId('alert-list-header').getByText('Resolved', { exact: true })).toBeVisible();
  // testdata-states fires all the time, so the range has it, still firing
  const row = page.getByTestId('alert-row').filter({ hasText: 'testdata-states' }).first();
  await expect(row).toBeVisible();
  await expect(row).toContainText(/Firing|Today|Yesterday/);
});

test('the History tab keeps the time range in the address', async ({ gotoPage, page }) => {
  await gotoPage('/alerts?tab=history&from=now-6h&to=now');
  await expect(page.getByRole('button', { name: /Last 6 hours/ })).toBeVisible();
  await gotoPage('/alerts?tab=history');
  await expect(page.getByRole('button', { name: /Last 24 hours/ })).toBeVisible();
});

test('the Alerts page reads the Model and Entity filters from the address, and Clear filters empties them', async ({
  gotoPage,
  page,
}) => {
  await gotoPage(`/alerts?model=${encodeURIComponent('custom/testdata-states')}`);
  await openFilters(page);
  await expect(page.getByRole('combobox', { name: 'Model', exact: true })).toHaveValue('testdata-states');
  const rows = page.getByTestId('alert-row');
  await expect(rows.first()).toBeVisible();
  for (const text of await rows.allTextContents()) {
    expect(text).toContain('testdata-states');
  }
  // An entity of the model narrows it further
  await openFilters(page);
  await page.getByRole('combobox', { name: 'Entity', exact: true }).click();
  await page.getByRole('option').nth(1).click();
  await expect(page).toHaveURL(/entity=/);
  const some = await rows.count();
  expect(some).toBeGreaterThan(0);
  await page.keyboard.press('Escape');
  await page.getByRole('button', { name: 'Clear filters' }).click();
  await expect(page).not.toHaveURL(/model=|entity=/);
  await openFilters(page);
  await expect(page.getByRole('combobox', { name: 'Model', exact: true })).toHaveValue('All');
});
