import { test, expect } from './fixtures';
import { stamp } from './helpers/ids';
import pluginJson from '../src/plugin.json';

const teamsURL = `/api/plugins/${pluginJson.id}/resources/teams`;

test("a team's default models are an ordered list: added, moved, removed, saved in order", async ({
  gotoPage,
  page,
}) => {
  const team = await page.request.post('/api/teams', { data: { name: `e2e-defaults-${stamp()}` } });
  expect(team.ok()).toBeTruthy();
  const teamId: number = (await team.json()).teamId;
  const put = () =>
    page.waitForResponse((r) => r.url().endsWith(`/resources/teams/${teamId}`) && r.request().method() === 'PUT');
  const rows = () => page.getByTestId('default-model-row');
  const add = async (name: string) => {
    const picker = page.getByRole('combobox', { name: 'Add a default model' });
    await picker.click();
    // The list is long: filter it
    await picker.fill(name);
    await page.getByRole('option', { name, exact: true }).click();
  };
  try {
    await gotoPage(`/settings?team=${teamId}`);
    await expect(page.getByTestId('default-models')).toBeVisible();
    await add('online-shop');
    await add('portal');
    await add('testdata-demo');
    await expect(rows()).toHaveText(['online-shop', 'portal', 'testdata-demo']);
    // Move portal up and remove testdata-demo
    await rows().nth(1).getByLabel('Move up').click();
    await rows()
      .nth(2)
      .getByLabel(/^Remove/)
      .click();
    await expect(rows()).toHaveText(['portal', 'online-shop']);
    const saved = put();
    await page.getByRole('button', { name: 'Save the notification settings' }).click();
    expect((await saved).ok()).toBeTruthy();
    const stored = await (await page.request.get(`${teamsURL}/${teamId}`)).json();
    expect(stored.settings.defaultModels).toEqual(['custom/portal', 'custom/online-shop']);
    expect(stored.settings.lastChange).toMatchObject({ what: 'default models' });
    // Shown again in the order saved
    await page.reload();
    await expect(rows()).toHaveText(['portal', 'online-shop']);
  } finally {
    await page.request.delete(`/api/teams/${teamId}`);
  }
});

test('the dashboard has View as after Health model: My teams, and a team puts its default models first', async ({
  page,
}) => {
  const team = await page.request.post('/api/teams', { data: { name: `e2e-viewas-${stamp()}` } });
  expect(team.ok()).toBeTruthy();
  const teamId: number = (await team.json()).teamId;
  try {
    // The admin is a Grafana Admin: every team is a choice
    const saved = await page.request.put(`${teamsURL}/${teamId}`, {
      data: { defaultModels: ['custom/portal', 'custom/online-shop'] },
    });
    expect(saved.ok()).toBeTruthy();
    const base = '/d/azxmod-healthmodels-model/health-model?var-model=custom%2Fstorefront';
    await page.goto(`${base}&var-viewAs=${teamId}`);
    const label = (name: string) => page.getByTestId(`data-testid Dashboard template variables submenu Label ${name}`);
    await expect(label('Health model')).toBeVisible();
    await expect(label('View as')).toBeVisible();
    await expect(page).toHaveURL(new RegExp(`var-viewAs=${teamId}`));
    await page.getByRole('combobox').first().click();
    await expect
      .poll(async () => (await page.getByRole('option').allTextContents()).slice(0, 2))
      .toEqual(['portal', 'online-shop']);
  } finally {
    await page.request.delete(`/api/teams/${teamId}`);
  }
});
