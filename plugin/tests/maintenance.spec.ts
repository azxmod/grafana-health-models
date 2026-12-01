import type { APIRequestContext, BrowserContext, Page } from '@playwright/test';
import { test, expect, makeTeam, sharedState } from './fixtures';
import { runId } from './helpers/ids';

// Changes what other specs read: runs alone among the files that do (see sharedState)
sharedState();
import pluginJson from '../src/plugin.json';

// The Maintenance page on the custom models (stack/models/custom/): the schedule drawer with two models and entities, the
// Repeats row (Once, Every), Edit on an upcoming and on a running window, End now and Delete behind a
// confirmation, the Past tab, what a Viewer who owns nothing may not do, the link that opens the drawer filled in, and
// two people editing the same upcoming window. Every window's name starts with this run's tag; the hook below deletes
// them (ended windows are kept 30 days).
const run = runId();
const model = 'custom/testdata-demo';
const tag = `e2e-maint-${run}`;
const resource = `/api/plugins/${pluginJson.id}/resources/maintenance`;
const admin = `Basic ${Buffer.from('admin:admin').toString('base64')}`;

// One worker runs the file, so its tag is one run's
test.describe.configure({ mode: 'serial' });
const contexts: BrowserContext[] = [];

// A team with one Viewer who owns no model
let outsiders: Awaited<ReturnType<typeof makeTeam>>;
test.beforeAll(async () => {
  test.setTimeout(150_000);
  outsiders = await makeTeam(`e2e-maint-outsiders-${run}`, [`e2e-outsider-${run}`]);
});
test.afterAll(async () => {
  await outsiders?.drop();
});

test.afterEach(async ({ playwright, baseURL }) => {
  for (const c of contexts.splice(0)) {
    await c.close().catch(() => undefined);
  }
  const api = await playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: admin } });
  try {
    const { windows } = await (await api.get(resource)).json();
    for (const w of windows ?? []) {
      if (String(w.name ?? '').startsWith(tag)) {
        await api.delete(`${resource}/${w.id}`).catch(() => undefined);
      }
    }
  } finally {
    await api.dispose();
  }
});

/** An upcoming window two hours from now on the TestData model, made through the resource. */
async function upcoming(request: APIRequestContext, name: string) {
  const start = new Date(Date.now() + 2 * 3600_000).toISOString();
  const targets = [{ modelId: model }];
  const r = await request.post(resource, { data: { name, targets, start, duration: '30m', reason: 'e2e' } });
  expect(r.ok(), await r.text()).toBeTruthy();
  return r.json();
}

const rowOf = (page: Page, text: string) => page.getByTestId('window-row').filter({ hasText: text });

test('schedule two models from the drawer, one the Model and one with entities, then end it now', async ({
  gotoPage,
  page,
}) => {
  test.setTimeout(120_000);
  const name = `${tag} drawer`;
  await gotoPage('/maintenance');
  await page.getByRole('button', { name: 'Schedule maintenance', exact: true }).click();
  const drawer = page.getByRole('dialog');
  await expect(drawer.getByText('Schedule maintenance')).toBeVisible();
  await drawer.getByPlaceholder('Database upgrade').fill(name);
  await drawer.getByPlaceholder('Why the work is needed').fill('e2e drawer');
  // Once, from now, for 2 h
  await drawer.getByRole('combobox', { name: 'For' }).click();
  await page.getByRole('option', { name: '2 h', exact: true }).click();
  await expect(drawer.getByTestId('maintenance-fact')).toContainText(/^ends /);
  // Targets: the TestData model (all entities), and the online shop with two entities, in one modal
  await drawer.getByRole('button', { name: 'Select targets' }).click();
  const modal = page.getByRole('dialog').last();
  const graph = modal.getByRole('tree');
  await graph.getByRole('checkbox', { name: 'testdata-demo', exact: true }).check({ force: true });
  await graph.getByRole('button', { name: 'Expand online-shop' }).click();
  const search = modal.getByRole('textbox', { name: 'Search targets' });
  await search.fill('Order queue');
  await graph.getByRole('checkbox', { name: 'online-shop: Order queue' }).first().check({ force: true });
  await search.fill('Storage');
  await graph.getByRole('checkbox', { name: 'online-shop: Storage account' }).first().check({ force: true });
  await modal.getByRole('button', { name: 'Apply' }).click();
  await expect(drawer.getByTestId('maintenance-target').filter({ hasText: 'online-shop' })).toContainText(
    'Order queue, Storage account'
  );
  // Schedule is in the footer, right-aligned
  await drawer.getByTestId('maintenance-footer').getByRole('button', { name: 'Schedule', exact: true }).click();

  // It starts now: on Scheduled with the running bar, one row, the targets in a line
  const row = rowOf(page, name);
  // The page shows its rows once every source has answered (a slow Azure listing included)
  await expect(row).toBeVisible({ timeout: 20_000 });
  await expect(row.getByTestId('window-targets')).toHaveText(
    /^online-shop: .*Order queue.*, testdata-demo$|testdata-demo/
  );
  await expect(row.getByTestId('window-bar')).toBeVisible();
  // A running window has Edit and End now (and no Delete); End now asks first
  await expect(row.getByRole('button', { name: 'Edit' })).toBeVisible();
  await expect(row.getByRole('button', { name: 'Delete' })).toHaveCount(0);
  await row.getByRole('button', { name: 'End now' }).click();
  const confirm = page.getByRole('dialog');
  await expect(confirm).toContainText(`End “${name}”?`);
  await confirm.getByRole('button', { name: 'End now' }).click();
  await expect(rowOf(page, name)).toHaveCount(0);

  // Past is read-only
  await page.getByRole('radio', { name: 'Past', exact: true }).dispatchEvent('click');
  await expect(page).toHaveURL(/tab=past/);
  const past = rowOf(page, name);
  await expect(past).toBeVisible();
  await expect(past.getByRole('button')).toHaveCount(0);
  await expect(past.getByTestId('window-bar')).toHaveCount(0);
  await expect(past).toContainText('ended early');
});

test('an upcoming window is edited, and deleted after a confirmation naming its models', async ({ gotoPage, page }) => {
  const name = `${tag} edit`;
  await upcoming(page.request, name);
  await gotoPage('/maintenance');
  await rowOf(page, name).getByRole('button', { name: 'Edit' }).click();
  const drawer = page.getByRole('dialog');
  await expect(drawer.getByText('Edit maintenance')).toBeVisible();
  const field = drawer.getByPlaceholder('Database upgrade');
  await expect(field).toHaveValue(name);
  await expect(drawer.getByTestId('maintenance-target')).toHaveCount(1);
  await field.fill(`${name} changed`);
  await drawer.getByRole('button', { name: 'Save', exact: true }).click();
  const row = rowOf(page, `${name} changed`);
  await expect(row).toBeVisible();
  await row.getByRole('button', { name: 'Delete' }).click();
  const confirm = page.getByRole('dialog');
  await expect(confirm).toContainText(`Delete “${name} changed”? It covers testdata-demo.`);
  await confirm.getByRole('button', { name: 'Delete' }).click();
  await expect(rowOf(page, `${name} changed`)).toHaveCount(0);
});

test('edit a running window: its start is fixed, its name can change, and End now stays', async ({
  gotoPage,
  page,
}) => {
  const name = `${tag} running`;
  const r = await page.request.post(resource, {
    data: { name, targets: [{ modelId: model }], duration: '30m', reason: 'e2e' },
  });
  expect(r.ok(), await r.text()).toBeTruthy();
  const w = await r.json();
  await gotoPage('/maintenance');
  await rowOf(page, name).getByRole('button', { name: 'Edit' }).click();
  const drawer = page.getByRole('dialog');
  await expect(drawer.getByText('Edit maintenance')).toBeVisible();
  // The start is read-only
  await expect(drawer.getByText('Started', { exact: true })).toBeVisible();
  await expect(drawer.getByRole('textbox', { name: 'Starts' })).toHaveValue(/\d{1,2} \w{3} \d\d:\d\d/);
  await expect(drawer.getByRole('textbox', { name: 'Starts' })).toHaveAttribute('readonly', '');
  await drawer.getByPlaceholder('Database upgrade').fill(`${name} renamed`);
  const saved = page.waitForResponse(
    (x) => x.url().includes('/resources/maintenance/') && x.request().method() === 'PUT'
  );
  await drawer.getByRole('button', { name: 'Save', exact: true }).click();
  const res = await saved;
  expect(res.status()).toBe(200);
  const v = await res.json();
  expect(v.start).toBe(w.start);
  expect(v.status).toBe('active');
  await expect(rowOf(page, `${name} renamed`).getByRole('button', { name: 'End now' })).toBeVisible();
});

test('a Viewer who owns nothing sees the windows and may not schedule, edit or end them', async ({
  page,
  browser,
  baseURL,
}) => {
  test.setTimeout(150_000);
  const name = `${tag} outsider`;
  const w = await upcoming(page.request, name);
  const context = await browser.newContext({ baseURL, extraHTTPHeaders: { Authorization: outsiders.users[0].auth } });
  contexts.push(context);
  const p = await context.newPage();
  await p.goto(`/a/${pluginJson.id}/maintenance`);
  const body = { name, targets: [{ modelId: model }], duration: '1h', reason: 'e2e', rev: w.rev };
  expect((await p.request.post(resource, { data: body })).status()).toBe(403);
  expect((await p.request.put(`${resource}/${w.id}`, { data: body })).status()).toBe(403);
  expect((await p.request.post(`${resource}/${w.id}/end`, { data: {} })).status()).toBe(403);
  expect((await p.request.delete(`${resource}/${w.id}`)).status()).toBe(403);
  expect((await p.request.get(resource)).status()).toBe(200);
});

test('the schedule link opens the drawer with the model as the first target', async ({ gotoPage, page }) => {
  await gotoPage(`/maintenance?schedule=1&model=${encodeURIComponent(model)}`);
  const drawer = page.getByRole('dialog');
  await expect(drawer.getByText('Schedule maintenance')).toBeVisible();
  await expect(drawer.getByTestId('maintenance-target')).toHaveCount(1);
  await expect(drawer.getByTestId('maintenance-target')).toContainText('testdata-demo');
  await drawer.getByRole('button', { name: 'Cancel' }).click();
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await expect(page).not.toHaveURL(/schedule=1/);
});

test('two people editing the same upcoming window: the second is told who changed it', async ({
  page,
  browser,
  baseURL,
}) => {
  const name = `${tag} conflict`;
  await upcoming(page.request, name);
  const open = async () => {
    const context = await browser.newContext({ baseURL, extraHTTPHeaders: { Authorization: admin } });
    contexts.push(context);
    const p = await context.newPage();
    await p.goto(`/a/${pluginJson.id}/maintenance`);
    await rowOf(p, name).getByRole('button', { name: 'Edit' }).click();
    await expect(p.getByRole('dialog').getByPlaceholder('Database upgrade')).toHaveValue(name);
    return p;
  };
  const alice = await open();
  const bob = await open();
  const save = async (p: Page, text: string) => {
    await p.getByRole('dialog').getByPlaceholder('Database upgrade').fill(text);
    const saved = p.waitForResponse(
      (r) => r.url().includes('/resources/maintenance/') && r.request().method() === 'PUT'
    );
    await p.getByRole('dialog').getByRole('button', { name: 'Save', exact: true }).click();
    return saved;
  };
  expect((await save(alice, `${name} alice`)).status()).toBe(200);
  const refused = await save(bob, `${name} bob`);
  expect(refused.status()).toBe(409);
  expect((await refused.json()).conflict.current.name).toBe(`${name} alice`);
  const dialog = bob.getByRole('dialog');
  await expect(dialog.getByText('Not saved', { exact: true })).toBeVisible();
  await expect(dialog.getByText(/was changed by admin/)).toBeVisible();
  // The form shows what Alice saved
  await expect(dialog.getByPlaceholder('Database upgrade')).toHaveValue(`${name} alice`);
});

test("the entity header's Schedule maintenance opens the Maintenance form on that entity", async ({ page }) => {
  await page.goto(
    `/d/azxmod-healthmodels-model?var-ds=azxmod-healthmodels-datasource&var-model=${encodeURIComponent(model)}`
  );
  // A click on the entity's card picks it; its header has the button
  await page.getByTestId('health-graph-card').filter({ hasText: 'Random walk' }).click();
  await expect(page).toHaveURL(/var-entity=random-walk/);
  // Grafana draws a panel once it is on screen: scroll down to the header
  await page.mouse.move(400, 400);
  await page.mouse.wheel(0, 600);
  await expect(page.getByTestId('entity-header')).toContainText('Random walk');
  await page.getByTestId('entity-header').getByText('Schedule maintenance').click();
  await expect(page).toHaveURL(/\/a\/azxmod-healthmodels-app\/maintenance\?schedule=1/);
  await expect(page.getByRole('heading', { name: 'Schedule maintenance', exact: true })).toBeVisible();
  // The first target is that model with that entity, a card: the Entities badge and the entity as text
  const card = page.getByTestId('maintenance-target').first();
  await expect(card).toContainText('Entities');
  await expect(card).toContainText('Random walk');
});

/** A repeating window that began ten minutes ago and lasts an hour, every day, in UTC: an occurrence is running. */
async function runningSeries(request: APIRequestContext, name: string) {
  const at = new Date(Date.now() - 10 * 60_000).toISOString().slice(11, 16);
  // from two days ago: a run that began before midnight UTC is still the running occurrence
  const startsOn = new Date(Date.now() - 2 * 86_400_000).toISOString().slice(0, 10);
  const repeat = { interval: 1, unit: 'day', at, minutes: 60, location: 'UTC', startsOn };
  const r = await request.post(resource, {
    data: { name, targets: [{ modelId: model }], repeat, reason: 'e2e' },
  });
  expect(r.ok(), await r.text()).toBeTruthy();
  return r.json();
}

test('a repeating window is one row with its rule in words and the repeat icon; End now ends this occurrence and the next waits', async ({
  gotoPage,
  page,
}) => {
  const name = `${tag} series`;
  const w = await runningSeries(page.request, name);
  expect(w.repeat.startsOn).toMatch(/^\d{4}-\d\d-\d\d$/);
  await gotoPage('/maintenance');
  const row = rowOf(page, name);
  await expect(row).toBeVisible();
  await expect(row.getByTestId('window-bar')).toBeVisible();
  await expect(row.getByTestId('window-repeat')).toBeVisible();
  await expect(row.getByTestId('window-targets')).toContainText(
    /^Every day \d\d:\d\d – \d\d:\d\d( \([^)]+\))? · testdata-demo$/
  );
  // The actions are in fixed slots: End now, Edit, Delete
  await expect(row.getByRole('button', { name: 'End now' })).toBeVisible();
  await expect(row.getByRole('button', { name: 'Edit' })).toBeVisible();
  await expect(row.getByRole('button', { name: 'Delete the repeating window' })).toBeVisible();
  await row.getByRole('button', { name: 'End now' }).click();
  const confirm = page.getByRole('dialog');
  await expect(confirm).toContainText('End this occurrence of');
  await confirm.getByRole('button', { name: 'End now' }).click();
  // The series is upcoming again: no bar, the next occurrence's start
  await expect(rowOf(page, name).getByRole('button', { name: 'End now' })).toHaveCount(0);
  // The occurrence that ran is on Past, marked as part of the series
  await page.getByRole('radio', { name: 'Past', exact: true }).dispatchEvent('click');
  const past = rowOf(page, name);
  await expect(past).toHaveCount(1);
  await expect(past.getByTestId('window-repeat')).toBeVisible();
  await expect(past.getByRole('button')).toHaveCount(0);
});

test('a repeating window is scheduled from the drawer, and deleting it removes the series', async ({
  gotoPage,
  page,
}) => {
  test.setTimeout(120_000);
  const name = `${tag} drawer series`;
  await gotoPage('/maintenance');
  await page.getByRole('button', { name: 'Schedule maintenance', exact: true }).click();
  const drawer = page.getByRole('dialog');
  await drawer.getByPlaceholder('Database upgrade').fill(name);
  await drawer.getByPlaceholder('Why the work is needed').fill('e2e series');
  await drawer.getByRole('radio', { name: 'Every' }).dispatchEvent('click');
  await drawer.getByLabel('Repeat interval').fill('2');
  await drawer.getByRole('button', { name: 'Select targets' }).click();
  await page
    .getByRole('dialog')
    .last()
    .getByRole('checkbox', { name: 'testdata-demo', exact: true })
    .check({ force: true });
  await page.getByRole('dialog').last().getByRole('button', { name: 'Apply' }).click();
  await drawer.getByTestId('maintenance-footer').getByRole('button', { name: 'Schedule', exact: true }).click();
  const row = rowOf(page, name);
  await expect(row).toBeVisible({ timeout: 20_000 });
  await expect(row.getByTestId('window-targets')).toContainText('Every 2 weeks on Sun 02:00 – 04:00');
  await expect(row.getByTestId('window-bar')).toHaveCount(1);
  // Edit opens the form on Every with the rule filled in
  await row.getByRole('button', { name: 'Edit' }).click();
  await expect(page.getByRole('dialog').getByRole('radio', { name: 'Every', checked: true })).toBeVisible();
  await expect(page.getByRole('dialog').getByTestId('repeat-line')).toContainText('Every 2 weeks on Sun');
  await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click();
  await row.getByRole('button', { name: 'Delete the repeating window' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
  await expect(rowOf(page, name)).toHaveCount(0);
});

test('a window that lasts longer than the gap between its occurrences is refused', async ({ page }) => {
  const repeat = { interval: 1, unit: 'day', at: '02:00', minutes: 25 * 60, location: 'UTC' };
  const r = await page.request.post(resource, {
    data: { name: `${tag} overlap`, targets: [{ modelId: model }], repeat, reason: 'e2e' },
  });
  expect(r.status()).toBe(400);
  expect((await r.json()).message).toContain('gap between occurrences');
});

test('Schedule maintenance is in the list row after the Scheduled | Past switch, not in the page toolbar', async ({
  gotoPage,
  page,
}) => {
  await gotoPage('/maintenance');
  const box = page.getByTestId('maintenance-box');
  await expect(box.getByRole('button', { name: 'Schedule maintenance', exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Schedule maintenance', exact: true })).toHaveCount(1);
  const sw = (await box.getByRole('radiogroup', { name: 'View' }).boundingBox())!;
  const add = (await box.getByRole('button', { name: 'Schedule maintenance', exact: true }).boundingBox())!;
  expect(add.x).toBeGreaterThan(sw.x + sw.width);
  expect(Math.abs(add.y - sw.y)).toBeLessThan(20);
});
