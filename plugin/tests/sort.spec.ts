import { test, expect, makeTeam } from './fixtures';
import { runId } from './helpers/ids';

// Every list sorts on its column headers the same way: a click sorts by the column (`?sort=<column>`), the next click
// reverses it (`-<column>`), the third goes back to the list's own order. The default order stays without one.

const sorted = (names: string[], desc = false) => {
  const out = [...names].sort((a, b) => a.localeCompare(b, undefined, { numeric: true, sensitivity: 'base' }));
  return desc ? out.reverse() : out;
};

test('the Models list sorts by Model on a click, reverses on the next and goes back on the third', async ({
  gotoPage,
  page,
}) => {
  await gotoPage('/models');
  const names = () => page.getByTestId('row-name').allTextContents();
  await expect(page.getByTestId('model-row').first()).toBeVisible();
  const own = await names();
  const head = page.getByTestId('sort-model');

  await head.click();
  await expect(page).toHaveURL(/models\?.*sort=model(&|$)/);
  await expect(head).toHaveAttribute('aria-pressed', 'true');
  await expect.poll(names).toEqual(sorted(own));

  await head.click();
  await expect(page).toHaveURL(/sort=-model/);
  await expect.poll(names).toEqual(sorted(own, true));

  await head.click();
  await expect(page).not.toHaveURL(/sort=/);
  await expect(head).toHaveAttribute('aria-pressed', 'false');
  await expect.poll(names).toEqual(own);
});

test('a ?sort= in the address sorts the Teams list, and a column the list does not have is ignored', async ({
  gotoPage,
  page,
}) => {
  const run = runId();
  const teams = [await makeTeam(`e2e-sort-a-${run}`), await makeTeam(`e2e-sort-b-${run}`)];
  try {
    await gotoPage('/settings?sort=-team');
    const names = () =>
      page
        .getByTestId('team-row')
        .locator('a[aria-label^="Team settings of"]')
        .evaluateAll((els) => els.map((e) => (e.getAttribute('aria-label') ?? '').replace('Team settings of ', '')));
    await expect(page.getByTestId('team-row').first()).toBeVisible();
    await expect
      .poll(async () => (await names()).filter((n) => n.endsWith(run)))
      .toEqual(teams.map((t) => t.name).reverse());
    const down = await names();
    expect(down).toEqual(sorted(down, true));
    await expect(page.getByTestId('sort-team')).toHaveAttribute('aria-pressed', 'true');

    await gotoPage('/settings?sort=nope');
    await expect(page.getByTestId('team-row').first()).toBeVisible();
    await expect(page.getByTestId('sort-team')).toHaveAttribute('aria-pressed', 'false');
  } finally {
    for (const t of teams) {
      await t.drop();
    }
  }
});

test("Diagnostics sorts by Severity, and the model page's tabs sort their own lists without touching the address", async ({
  gotoPage,
  page,
}) => {
  await gotoPage('/diagnostics');
  await expect(page.getByTestId('diagnostic-row').first()).toBeVisible();
  await page.getByTestId('sort-severity').click();
  await expect(page).toHaveURL(/diagnostics\?sort=severity$/);

  await gotoPage(`/models/${encodeURIComponent('custom/online-shop')}?tab=commitments`);
  const head = page.getByTestId('sort-commitment');
  await expect(page.getByTestId('commitment-row').first()).toBeVisible();
  await head.click();
  await expect(head).toHaveAttribute('aria-pressed', 'true');
  await expect(page).not.toHaveURL(/sort=/);
  const up = await page
    .getByTestId('commitment-row')
    .evaluateAll((rows) => rows.map((r) => r.querySelectorAll('span')[1]?.textContent ?? ''));
  expect(up).toEqual(sorted(up));
});
