import { test, expect } from './fixtures';

// The Schedule maintenance form (the model page's, the Maintenance page's and Edit's): the Details box (name, reason),
// the Schedule box (Once or Every: Every N days, weeks or months, Starts on, Ends, the time zone), the Targets box
// (a row per model) and the footer with Schedule and Cancel

const model = 'custom/online-shop';

async function openFromPage(
  page: import('@playwright/test').Page,
  gotoPage: (p?: string) => Promise<unknown>,
  id = model
) {
  await gotoPage(`/models/${encodeURIComponent(id)}?tab=maintenance`);
  await page.getByTestId('model-maintenance').getByRole('button', { name: 'Schedule maintenance' }).click();
  return page.getByRole('dialog').last();
}

test('opened from a model page: Once from now for an hour in the browser zone, where it ends, the reason counter', async ({
  gotoPage,
  page,
}) => {
  await page.setViewportSize({ width: 1500, height: 900 });
  const form = await openFromPage(page, gotoPage);
  await expect(form.getByText('Schedule maintenance').first()).toBeVisible();
  // The model is the first target
  await expect(form.getByTestId('maintenance-target').first()).toContainText('online-shop');
  // Once is the default, for an hour; where it ends is small text after the "for" select
  await expect(form.getByRole('radio', { name: 'Once', checked: true })).toBeVisible();
  await expect(form.getByRole('combobox', { name: 'For' })).toBeVisible();
  const fact = form.getByTestId('maintenance-fact');
  await expect(fact).toContainText(/^ends \d{1,2} \w{3} \d\d:\d\d$/);
  // "for" changes it at once; the zone control is at the right of the row
  await form.getByRole('combobox', { name: 'For' }).click();
  await page.getByRole('option', { name: '4 h' }).click();
  await expect(fact).toContainText(/^ends \d{1,2} \w{3} \d\d:\d\d$/);
  await expect(form.getByRole('button', { name: /^Time zone: / })).toBeVisible();
  // The reason's limit is its counter, at the right of its label
  await form.getByPlaceholder('Why the work is needed').fill('abc');
  await expect(form.getByText('3/200')).toBeVisible();
  // Something is entered: Cancel asks first
  await form.getByRole('button', { name: 'Cancel' }).click();
  await page.getByRole('button', { name: 'Discard' }).click();
  await expect(page.getByRole('dialog')).toHaveCount(0);
});

test('Repeating: every N weeks on weekdays, monthly by days or by an ordinal weekday plus an offset, with the line in words last', async ({
  gotoPage,
  page,
}) => {
  const form = await openFromPage(page, gotoPage);
  await form.getByRole('radio', { name: 'Every' }).dispatchEvent('click');
  const line = form.getByTestId('repeat-line');
  // Every week on Sunday at 02:00 for 2 h, from today
  await expect(line).toContainText(/^Every Sun 02:00 – 04:00, next: \d+ \w{3} \(.+\)$/);
  await form.getByLabel('Repeat interval').fill('2');
  await expect(line).toContainText('Every 2 weeks on Sun 02:00 – 04:00');
  await form.getByRole('button', { name: 'Mon', exact: true }).click();
  await expect(line).toContainText('Every 2 weeks on Mon, Sun 02:00 – 04:00');
  // Every month: Day (several) or The first … last weekday plus an offset; the unselected line is greyed until chosen
  await form.getByRole('combobox', { name: 'Unit' }).click();
  await page.getByRole('option', { name: /^months?$/ }).click();
  await expect(form.getByRole('radio', { name: 'Day', checked: true })).toBeVisible();
  await expect(line).toContainText(/Every 2 months, day 15 02:00 – 04:00/);
  await form.getByRole('radio', { name: 'The' }).dispatchEvent('click');
  await expect(form.getByRole('radio', { name: 'The', checked: true })).toBeVisible();
  await expect(line).toContainText(/Every 2 months, first Sun 02:00 – 04:00/);
  await form.getByLabel('Offset days').fill('4');
  await expect(line).toContainText(/first Sun \+4 days/);
  // Starts on, Ends, and the zone are in the frame too; the line is the last thing in the Schedule box
  await expect(form.getByLabel('Starts on')).toBeVisible();
  await expect(form.getByRole('combobox', { name: 'Ends' })).toBeVisible();
  const y = async (l: ReturnType<typeof form.locator>) => (await l.first().boundingBox())!.y;
  expect(await y(line)).toBeGreaterThan(await y(form.getByRole('combobox', { name: 'Ends' })));
  expect(await y(line)).toBeLessThan(await y(form.getByTestId('maintenance-targets')));
  // A window longer than the gap between its occurrences is refused in words
  await form.getByRole('combobox', { name: 'Unit' }).click();
  await page.getByRole('option', { name: /^days?$/ }).click();
  await form.getByLabel('Repeat interval').fill('1');
  await form.getByRole('combobox', { name: 'For' }).click();
  await page.getByRole('option', { name: 'Custom…' }).click();
  await form.getByLabel('Duration hours').fill('25');
  await form.getByPlaceholder('Database upgrade').fill('Overlap');
  await form.getByPlaceholder('Why the work is needed').fill('x');
  await form.getByRole('button', { name: 'Schedule', exact: true }).click();
  await expect(form.getByText(/longer than the gap between occurrences/)).toBeVisible();
});

test('Select targets opens one modal with the models and their graphs: a model is all its entities, entities narrow it', async ({
  gotoPage,
  page,
}) => {
  const form = await openFromPage(page, gotoPage, 'custom/online-shop');
  const target = form.getByTestId('maintenance-target').first();
  // The target is a card: the name and the Model badge, no editor
  await expect(target).toContainText('online-shop');
  await expect(target).toContainText('Model');
  await expect(target.getByRole('checkbox')).toHaveCount(0);
  await form.getByRole('button', { name: 'Select targets' }).click();
  const modal = page.getByRole('dialog').last();
  await expect(modal.getByText('Select targets', { exact: true })).toBeVisible();
  const graph = modal.getByRole('tree');
  // The models are the top nodes; the one that is a target is open and ticked, the others are closed
  await expect(graph.getByRole('checkbox', { name: 'online-shop', exact: true })).toBeChecked();
  await expect(graph.getByRole('checkbox', { name: 'testdata-demo', exact: true })).not.toBeChecked();
  await expect(graph.getByRole('button', { name: 'Expand testdata-demo' })).toBeVisible();
  // Its entities show included (checked, disabled) while the model is ticked
  const orders = graph.getByRole('checkbox', { name: 'online-shop: Orders API' }).first();
  await expect(orders).toBeDisabled();
  await expect(orders).toBeChecked();
  // The right pane lists what is selected, by model: All entities for online-shop
  const selected = modal.getByTestId('selected-pane');
  await expect(selected).toContainText('Selected (1)');
  await expect(selected).toContainText('All entities');
  // The search keeps the ancestors of a match
  await modal.getByRole('textbox', { name: 'Search targets' }).fill('Order queue');
  await expect(graph.getByRole('checkbox', { name: 'online-shop: Order queue' }).first()).toBeVisible();
  await modal.getByRole('textbox', { name: 'Search targets' }).fill('');
  // Untick the model, tick Orders API: that narrows the model, its entities below it are included
  await graph.getByRole('checkbox', { name: 'online-shop', exact: true }).uncheck({ force: true });
  await graph.getByRole('checkbox', { name: 'online-shop: Orders API' }).first().check({ force: true });
  await expect(graph.getByRole('checkbox', { name: 'online-shop: Order queue' }).first()).toBeDisabled();
  await expect(graph.getByRole('checkbox', { name: 'online-shop', exact: true })).not.toBeChecked();
  await expect(selected).toContainText('Orders API');
  // the x in the right pane removes the pick, and with the last pick the model
  await selected.getByRole('button', { name: 'Remove online-shop: Orders API' }).click();
  await expect(selected).toContainText('Selected (0)');
  await graph.getByRole('checkbox', { name: 'online-shop: Orders API' }).first().check({ force: true });
  await modal.getByRole('button', { name: 'Apply' }).click();
  // Back on the card: the Entities badge and the pick as text on a second row
  await expect(target).toContainText('Entities');
  await expect(target).toContainText('Orders API');
  await expect(target).not.toContainText('Order queue');
  // Ticking the model again is all its entities
  await form.getByRole('button', { name: 'Select targets' }).click();
  await page
    .getByRole('dialog')
    .last()
    .getByRole('checkbox', { name: 'online-shop', exact: true })
    .check({ force: true });
  await page.getByRole('dialog').last().getByRole('button', { name: 'Apply' }).click();
  await expect(target).toContainText('Model');
});

test('the cards are not clickable; Cancel in the modal drops the picks', async ({ gotoPage, page }) => {
  const form = await openFromPage(page, gotoPage, 'custom/online-shop');
  const target = form.getByTestId('maintenance-target').first();
  await target.click();
  // nothing opens: the modal is only reached with Select targets
  await expect(page.getByRole('heading', { name: 'Select targets' })).toHaveCount(0);
  await form.getByRole('button', { name: 'Select targets' }).click();
  const modal = page.getByRole('dialog').last();
  await expect(modal.getByRole('button', { name: 'Collapse online-shop' })).toBeVisible();
  await expect(modal.getByRole('button', { name: 'Expand testdata-demo' })).toBeVisible();
  await modal.getByRole('checkbox', { name: 'testdata-demo', exact: true }).check({ force: true });
  await modal.getByRole('button', { name: 'Cancel' }).click();
  await expect(form.getByTestId('maintenance-target')).toHaveCount(1);
});

test('Remove drops a card at once, without a question', async ({ gotoPage, page }) => {
  const form = await openFromPage(page, gotoPage);
  await expect(form.getByTestId('maintenance-target')).toHaveCount(1);
  await form.getByRole('button', { name: /^Remove/ }).click();
  await expect(form.getByTestId('maintenance-target')).toHaveCount(0);
  await expect(form.getByText(/No target yet/)).toBeVisible();
});

test('the name, the reason and the model are required: a star in their hint, and told when Schedule is pressed without them', async ({
  gotoPage,
  page,
}) => {
  const form = await openFromPage(page, gotoPage);
  const schedule = form.getByRole('button', { name: 'Schedule', exact: true });
  const reason = form.locator('#maintenance-reason');
  await expect(reason).toHaveJSProperty('tagName', 'TEXTAREA');
  await expect(form.getByPlaceholder('Database upgrade *')).toBeVisible();
  await expect(form.getByPlaceholder('Why the work is needed *')).toBeVisible();
  await expect(form.getByText('Name is required')).toHaveCount(0);
  await schedule.click();
  await expect(form.getByText('Name is required')).toBeVisible();
  await expect(form.getByText('Reason is required')).toBeVisible();
  await form.getByPlaceholder('Database upgrade').fill('Upgrade');
  await reason.fill('line one\nline two');
  await expect(form.getByText('17/200')).toBeVisible();
  await reason.fill('   ');
  await schedule.click();
  await expect(form.getByText('Reason is required')).toBeVisible();
  await expect(form.getByText('Name is required')).toHaveCount(0);
});

test('Schedule without a target says so', async ({ gotoPage, page }) => {
  await gotoPage('/maintenance?schedule=1');
  const form = page.getByRole('dialog');
  await expect(form.getByText(/No target yet/)).toBeVisible();
  await form.getByRole('button', { name: 'Schedule', exact: true }).click();
  await expect(form.getByText('Select at least one target: a model or entities of it.')).toBeVisible();
});

test('the form runs Details, Schedule, Targets in boxes; the footer is at the bottom, right-aligned', async ({
  gotoPage,
  page,
}) => {
  const form = await openFromPage(page, gotoPage);
  const y = async (l: ReturnType<typeof form.locator>) => (await l.first().boundingBox())!.y;
  const ys = [
    await y(form.getByPlaceholder('Database upgrade')),
    await y(form.locator('#maintenance-reason')),
    await y(form.getByTestId('repeat-row')),
    await y(form.getByTestId('maintenance-targets')),
  ];
  expect([...ys].sort((a, b) => a - b)).toEqual(ys);
  // The footer: Cancel then Schedule, right-aligned, inside the viewport whatever the form's length
  const footer = form.getByTestId('maintenance-footer');
  // The drawer slides in from the right: measure once the footer has stopped moving
  let last = '';
  await expect
    .poll(async () => {
      const now = JSON.stringify(await footer.boundingBox());
      const settled = now === last;
      last = now;
      return settled;
    })
    .toBe(true);
  const f = (await footer.boundingBox())!;
  const viewport = page.viewportSize()!;
  expect(f.y + f.height).toBeLessThanOrEqual(viewport.height + 1);
  const cancel = (await footer.getByRole('button', { name: 'Cancel' }).boundingBox())!;
  const schedule = (await footer.getByRole('button', { name: 'Schedule', exact: true }).boundingBox())!;
  expect(cancel.x).toBeLessThan(schedule.x);
  expect(schedule.x + schedule.width).toBeGreaterThan(f.x + f.width - 70);
  // It stays when the window is short and the form scrolls
  await page.setViewportSize({ width: viewport.width, height: 420 });
  await expect(footer.getByRole('button', { name: 'Schedule', exact: true })).toBeInViewport();
  const after = (await footer.boundingBox())!;
  expect(after.y + after.height).toBeLessThanOrEqual(421);
});

test('Select targets adds a model that is not in the window, as a card with the Model badge', async ({
  gotoPage,
  page,
}) => {
  const form = await openFromPage(page, gotoPage);
  await form.getByRole('button', { name: 'Select targets' }).click();
  const modal = page.getByRole('dialog').last();
  await modal.getByRole('tree').getByRole('checkbox', { name: 'testdata-demo', exact: true }).check({ force: true });
  await modal.getByRole('button', { name: 'Apply' }).click();
  const cards = form.getByTestId('maintenance-target');
  await expect(cards).toHaveCount(2);
  await expect(cards.filter({ hasText: 'testdata-demo' })).toContainText('Model');
  await expect(cards.filter({ hasText: 'online-shop' })).toHaveCount(1);
});

test('the time zone is the Schedule box action: the full IANA name with its offset, searchable, and Starts follows it', async ({
  gotoPage,
  page,
}) => {
  const form = await openFromPage(page, gotoPage);
  const zone = form.getByRole('button', { name: /^Time zone: / });
  await expect(zone).toHaveText(/^[A-Za-z_\/]+ · UTC[+-]\d\d:\d\d$/);
  await zone.click();
  await page.getByRole('combobox', { name: 'Time zone', exact: true }).fill('Tokyo');
  await page.getByRole('option', { name: /Asia\/Tokyo/ }).click();
  await expect(zone).toHaveText('Asia/Tokyo · UTC+09:00');
  // The zone is in the title row of the box, above its fields
  const y = async (l: ReturnType<typeof form.locator>) => (await l.first().boundingBox())!.y;
  expect(await y(zone)).toBeLessThan(await y(form.getByTestId('repeat-row')));
});
