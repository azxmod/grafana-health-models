import { Locator, Page } from '@playwright/test';

import { test, expect } from './fixtures';

// Every pick centers the picked card, whatever the viewer did to the view before, and the picked card again centers it
// again. custom/shared-nesting: the closed (Nested) sites move the pick to the full copy, which is centered as well.

const model = 'custom/shared-nesting';
const dashboard = `/d/azxmod-healthmodels-model/health-model?var-model=${encodeURIComponent(model)}&kiosk`;

/**
 * How far the center of a card is from the center of the graph's panel, in screen pixels; across only on the model page,
 * whose pick shows the card with its path and what it depends on, not centered down.
 */
const offCenter = async (card: Locator, box: Locator, acrossOnly = false) => {
  const [c, b] = [await card.boundingBox(), await box.boundingBox()];
  if (!c || !b) {
    throw new Error('card or graph not drawn');
  }
  const dx = c.x + c.width / 2 - (b.x + b.width / 2);
  return acrossOnly ? Math.abs(dx) : Math.hypot(dx, c.y + c.height / 2 - (b.y + b.height / 2));
};

/** A drag on the empty background of the graph, which moves the view. */
const dragView = async (page: Page, svg: Locator) => {
  const b = (await svg.boundingBox())!;
  await page.mouse.move(b.x + 6, b.y + 6);
  await page.mouse.down();
  await page.mouse.move(b.x + 120, b.y + 80, { steps: 5 });
  await page.mouse.up();
};

const settle = async (page: Page) => page.waitForTimeout(700);

for (const where of ['the dashboard', 'the model page']) {
  test(`${where}: a pick centers the card after a drag, and the picked card again centers it again`, async ({
    page,
    gotoPage,
  }) => {
    if (where === 'the model page') {
      await gotoPage(`/models/${encodeURIComponent(model)}`);
    } else {
      await page.goto(dashboard);
    }
    const box = where === 'the model page' ? page.getByTestId('model-graph') : page.locator('.react-grid-item').first();
    const cards = box.getByTestId('health-graph-card');
    await expect(cards.first()).toBeVisible();
    const svg = box.locator('svg:has([data-testid="health-graph-card"])').first();
    const across = where === 'the model page';
    const target = cards.filter({ hasText: 'site' }).first();
    await dragView(page, svg);
    await target.click();
    await settle(page);
    expect(await offCenter(target, box, across)).toBeLessThan(30);
    // Moved off again: the same card picked again comes back to the center
    await dragView(page, svg);
    await settle(page);
    expect(await offCenter(target, box, across)).toBeGreaterThan(30);
    await target.click();
    await settle(page);
    expect(await offCenter(target, box, across)).toBeLessThan(30);
  });
}

test('a click on a Nested card centers the full copy', async ({ page, gotoPage }) => {
  await gotoPage(`/models/${encodeURIComponent(model)}`);
  const box = page.getByTestId('model-graph');
  const cards = box.getByTestId('health-graph-card');
  await expect(cards.first()).toBeVisible();
  const nested = cards.filter({ has: page.getByTestId('nested-badge') }).first();
  const full = cards.filter({ has: page.getByTestId('shared-badge') }).first();
  await dragView(page, box.locator('svg:has([data-testid="health-graph-card"])').first());
  await nested.click();
  await settle(page);
  expect(await offCenter(full, box, true)).toBeLessThan(30);
});
