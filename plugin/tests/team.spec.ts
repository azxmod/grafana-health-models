import { test, expect } from './fixtures';
import { createUser, signedInAs } from './helpers/users';
import { runId } from './helpers/ids';
import pluginJson from '../src/plugin.json';

// A team of its own (e2e-team-<run>) with a team admin and a member, both Viewers, deleted at the end: the team admin
// saves the team's Teams channel, the member sees the settings read-only and the backend refuses their save.
const run = runId();
const password = `e2e-${run}-Pass1`;
const teamsURL = `/api/plugins/${pluginJson.id}/resources/teams`;

test('a team admin saves its channel; a member can not', async ({ page, browser, baseURL }) => {
  const request = page.request;
  const admin = `e2e-admin-${run}`;
  const member = `e2e-member-${run}`;
  const adminId = await createUser(request, admin, password);
  const memberId = await createUser(request, member, password);
  const team = await request.post('/api/teams', { data: { name: `e2e-team-${run}` } });
  expect(team.ok()).toBeTruthy();
  const teamId: number = (await team.json()).teamId;
  try {
    for (const id of [adminId, memberId]) {
      expect((await request.post(`/api/teams/${teamId}/members`, { data: { userId: id } })).ok()).toBeTruthy();
    }
    const promoted = await request.post(`/api/access-control/teams/${teamId}/users/${adminId}`, {
      data: { permission: 'Admin' },
    });
    expect(promoted.ok(), await promoted.text()).toBeTruthy();
    const channel = `19:e2e${run}@thread.tacv2`;

    // The team admin
    const a = await signedInAs(browser, baseURL, admin, password);
    await a.page.goto(`/a/${pluginJson.id}/settings?team=${teamId}`);
    await expect(a.page.getByText('No channel, Workflow link or contact point: the team gets no cards')).toBeVisible();
    await expect(
      a.page.getByText(new RegExp(`Changed by Grafana Admins and the team's admins: .*${admin}`))
    ).toBeVisible();
    await a.page.getByRole('textbox', { name: 'Teams channel' }).fill(channel);
    const saved = a.page.waitForResponse(
      (r) => r.url().endsWith(`/resources/teams/${teamId}`) && r.request().method() === 'PUT'
    );
    await expect(a.page.getByTestId('unsaved-note')).toBeVisible();
    await a.page.getByRole('button', { name: 'Save the notification settings' }).click();
    expect((await saved).ok()).toBeTruthy();
    await expect(a.page.getByTestId('saved-note')).toBeVisible();
    await a.context.close();

    const stored = await (await request.get(`${teamsURL}/${teamId}`)).json();
    expect(stored.settings).toMatchObject({ channel });
    expect(stored.settings.lastChange).toMatchObject({ by: admin, what: 'channel' });

    // The member: read-only, and the backend refuses a save
    const m = await signedInAs(browser, baseURL, member, password);
    await m.page.goto(`/a/${pluginJson.id}/settings?team=${teamId}`);
    await expect(m.page.getByRole('textbox', { name: 'Teams channel' })).toHaveValue(channel);
    await expect(m.page.getByRole('textbox', { name: 'Teams channel' })).toBeDisabled();
    await expect(m.page.getByRole('button', { name: /^Save/ })).toHaveCount(0);
    await expect(m.page.getByRole('button', { name: 'Edit' })).toHaveCount(0);
    await expect(m.page.getByRole('heading', { name: 'Models' })).toBeVisible();
    await expect(m.page.getByText(/^Changed by Grafana Admins and the team's/)).toBeVisible();
    const refused = await m.page.request.put(`${teamsURL}/${teamId}`, {
      data: { channel: '19:x@thread.tacv2' },
    });
    expect(refused.status()).toBe(403);
    await m.context.close();
  } finally {
    await request.delete(`/api/teams/${teamId}`);
    await request.delete(`/api/admin/users/${adminId}`);
    await request.delete(`/api/admin/users/${memberId}`);
  }
});

test('the Teams tab lists every Grafana team', async ({ gotoPage, page, baseURL }) => {
  const teams: Array<{ name: string }> = await (await page.request.get(teamsURL)).json();
  await gotoPage('/settings');
  // Other tests' teams come and go meanwhile
  for (const t of teams.filter((x) => !x.name.startsWith('e2e-')).slice(0, 5)) {
    await expect(page.getByTestId('team-row').getByText(t.name, { exact: true }).first()).toBeVisible();
  }
  const header = page.getByTestId('team-list-header');
  for (const name of ['Team', 'Channel', 'Owns', 'Acts on / follows', 'Last change']) {
    await expect(header.getByText(name, { exact: true })).toBeVisible();
  }
});

test('a team without a channel shows No channel on the Teams tab', async ({ gotoPage, page }) => {
  // Longer than the default 30 s: the wait below covers the teams' 30 s cache
  test.setTimeout(90000);
  const team = await page.request.post('/api/teams', { data: { name: `e2e-nochannel-${run}` } });
  expect(team.ok()).toBeTruthy();
  const teamId: number = (await team.json()).teamId;
  try {
    await gotoPage('/settings');
    const row = page.getByTestId('team-row').filter({ hasText: `e2e-nochannel-${run}` });
    // Grafana's teams are read at most every 30 s, so a team made a moment ago may take a reload or two
    await expect(async () => {
      await page.reload();
      await expect(row.getByText('No channel')).toBeVisible({ timeout: 5000 });
    }).toPass({ timeout: 75000 });
  } finally {
    await page.request.delete(`/api/teams/${teamId}`);
  }
});

test('a team admin adds a model it follows in the team drawer; the model page shows it', async ({ gotoPage, page }) => {
  const request = page.request;
  const name = `e2e-follow-${run}`;
  const made = await request.post('/api/teams', { data: { name } });
  expect(made.ok(), await made.text()).toBeTruthy();
  const teamId: number = (await made.json()).teamId;
  const model = 'custom/testdata-demo';
  const end = () =>
    request.put(`${teamsURL}/${teamId}/follow`, { data: { modelId: model, subscription: null }, timeout: 10000 });
  try {
    const channel = await request.put(`${teamsURL}/${teamId}`, {
      data: { channel: `19:e2efollow${run}@thread.tacv2` },
    });
    expect(channel.ok(), await channel.text()).toBeTruthy();
    await gotoPage(`/settings?team=${teamId}`);
    await page.getByRole('button', { name: 'Add a model' }).click();
    const dialog = page.getByRole('dialog');
    // The list is virtual and long: type to bring the model into view
    await dialog.getByRole('combobox', { name: 'Model' }).fill('testdata-demo');
    await page.getByRole('option', { name: /testdata-demo/ }).click();
    await dialog.getByRole('radio', { name: 'Follows' }).dispatchEvent('click');
    await dialog.getByRole('radio', { name: 'Unhealthy only' }).dispatchEvent('click');
    const saved = page.waitForResponse((r) => r.url().endsWith('/follow') && r.request().method() === 'PUT');
    await dialog.getByRole('button', { name: 'Save' }).click();
    expect((await saved).ok()).toBeTruthy();
    await expect(page.getByText('Follows: All entities · Unhealthy only')).toBeVisible();
    await gotoPage(`/models/${encodeURIComponent(model)}?tab=settings`);
    await expect(page.getByTestId('model-settings').getByText(name, { exact: true }).first()).toBeVisible();
    await expect(page.getByText('Follows: All entities · Unhealthy only')).toBeVisible();
  } finally {
    // The team goes even when ending the follow fails or times out
    await end().catch(() => undefined);
    await request.delete(`/api/teams/${teamId}`);
  }
});
