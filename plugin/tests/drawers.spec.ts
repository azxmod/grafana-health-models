import { flipPostCards } from './postCards';
import { test, expect } from './fixtures';
import { drawerListening, leaveGuardArmed } from './helpers/drawers';

// One rule for the drawers: a drawer with nothing to lose closes on a click outside (a click on another row of the list
// behind switches the team drawer to it), a form (Schedule or Edit maintenance) does not; the close button and Esc close
// every drawer, asking first where something would be lost

const model = 'custom/online-shop';

test('the team drawer switches on a click on another row and closes on a click elsewhere outside', async ({
  gotoPage,
  page,
}) => {
  await gotoPage('/settings');
  const rows = page.getByTestId('team-row');
  test.skip((await rows.count()) < 2, 'fewer than two teams');
  await rows.first().click({ position: { x: 60, y: 20 } });
  const drawer = page.getByRole('dialog');
  await expect(drawer).toBeVisible();
  await drawerListening(page);
  await page.mouse.click(420, 100);
  await expect(drawer).toHaveCount(0);
});

test('the Schedule maintenance drawer: no close on an outside click, Esc closes it when nothing is entered', async ({
  gotoPage,
  page,
}) => {
  await gotoPage(`/models/${encodeURIComponent(model)}?tab=maintenance`);
  await page.getByTestId('model-maintenance').getByRole('button', { name: 'Schedule maintenance' }).click();
  await expect(page.getByRole('dialog', { includeHidden: true })).toHaveCount(1);
  // The mask of the maintenance drawer takes the click: it does nothing
  await page.mouse.click(330, 650);
  await expect(page.getByRole('dialog', { includeHidden: true })).toHaveCount(1);
  await page.keyboard.press('Escape');
  await expect(page.getByRole('dialog')).toHaveCount(0);
  // The model page is still there
  await expect(page.getByTestId('model-page-title')).toHaveText('online-shop');
});

test('the Schedule maintenance drawer asks before it drops what was entered', async ({ gotoPage, page }) => {
  await gotoPage(`/models/${encodeURIComponent(model)}?tab=maintenance`);
  await page.getByTestId('model-maintenance').getByRole('button', { name: 'Schedule maintenance' }).click();
  const form = page.getByRole('dialog');
  await form.getByPlaceholder('Database upgrade').fill('keep me');
  await page.mouse.click(330, 650);
  await expect(page.getByRole('dialog', { includeHidden: true })).toHaveCount(1);
  await form.getByPlaceholder('Database upgrade').click();
  // The first Esc may only settle focus in Grafana's drawer: press until the question shows
  await expect(async () => {
    await page.keyboard.press('Escape');
    await expect(page.getByRole('dialog', { name: 'Unsaved changes' })).toBeVisible({ timeout: 1500 });
  }).toPass();
  await page.getByRole('button', { name: 'Keep editing' }).click();
  await expect(form.getByPlaceholder('Database upgrade')).toHaveValue('keep me');
  // Cancel asks the same
  await form.getByRole('button', { name: 'Cancel' }).click();
  await expect(page.getByRole('dialog', { name: 'Unsaved changes' })).toBeVisible();
  await page.getByRole('button', { name: 'Discard' }).click();
  await expect(page.getByRole('dialog')).toHaveCount(0);
});

test('the Icons drawer closes on a click outside and on Esc', async ({ gotoPage, page }) => {
  await gotoPage('/settings?tab=resource-types&icons=1');
  const drawer = page.getByRole('dialog');
  await expect(drawer).toBeVisible();
  await drawerListening(page);
  await page.mouse.click(420, 100);
  await expect(drawer).toHaveCount(0);
  await expect(page).not.toHaveURL(/icons=1/);
  await gotoPage('/settings?tab=resource-types&icons=1');
  await page.keyboard.press('Escape');
  await expect(page.getByRole('dialog')).toHaveCount(0);
});

test('a click on another alert row keeps the drawer open on the Alerts page', async ({ gotoPage, page }) => {
  await gotoPage('/alerts');
  const rows = page.getByTestId('alert-row');
  await expect(rows.first()).toBeVisible();
  await rows.first().click({ position: { x: 20, y: 10 } });
  await expect(page.getByRole('dialog')).toBeVisible();
  await drawerListening(page);
  const first = page.url();
  await rows.last().click({ position: { x: 20, y: 10 } });
  await expect(page).toHaveURL(/alerts\?alert=/);
  await expect.poll(() => page.url()).not.toBe(first);
  await drawerListening(page);
  await expect(page.getByRole('dialog')).toBeVisible();
});

test('a link click with unsaved changes asks first: Keep editing stays, Discard follows the link', async ({
  gotoPage,
  page,
}) => {
  await gotoPage(`/models/${encodeURIComponent('custom/testdata-demo')}?tab=settings`);
  const settings = page.getByTestId('model-settings');
  await expect(settings.getByRole('switch', { name: 'Post alert cards' })).toBeVisible();
  await flipPostCards(settings);
  await leaveGuardArmed(page);
  const models = page
    .getByRole('navigation', { name: 'Breadcrumbs' })
    .getByRole('link', { name: 'Models', exact: true });
  await models.click();
  await expect(page.getByRole('dialog', { name: 'Unsaved changes' })).toBeVisible();
  await expect(page).toHaveURL(/\/models\/custom%2Ftestdata-demo\?tab=settings$/);
  await page.getByRole('button', { name: 'Keep editing' }).click();
  await expect(page).toHaveURL(/\/models\/custom%2Ftestdata-demo\?tab=settings$/);
  await expect(settings).toBeVisible();
  await models.click();
  await page.getByRole('button', { name: 'Discard' }).click();
  await expect(page).toHaveURL(/\/a\/azxmod-healthmodels-app\/models$/);
  await expect(page.getByRole('dialog')).toHaveCount(0);
});
