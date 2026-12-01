import { test, expect, makeTeam } from './fixtures';
import { runId } from './helpers/ids';
import { fakeActivities, fakeURL, mentionedTags, setTags } from './helpers/notify';
import { createServiceAccount, grafanaURL } from './helpers/users';
import pluginJson from '../src/plugin.json';

// A team's tags: the Mentions box lists the tags of the channel's Teams team (read from the fake chat channel), saves
// the rules; the team's test card is a recovered card, which mentions no one. The team has a channel of its own, and the
// fake's tag list is put back at the end.
test.skip(!fakeURL, 'this Grafana does not post to the fake chat channel (GRAFANA_TEAMS_FAKE)');

const run = runId();

test('a team picks a tag in Mentions and saves its rules', async ({ page }) => {
  test.setTimeout(120000);
  const channel = `19:e2ementions${run}@thread.tacv2`;
  const group = '0b1c2d3e-4f50-4162-8394-a5b6c7d8e9f0';
  const tag = { id: `dGFnLW9uY2FsbA${run}`, name: `oncall-${run}` };
  const team = await makeTeam(`e2e-mentions-${run}`);
  try {
    await setTags([tag, { id: 'dGFnLXNyZQ==', name: `sre-${run}` }]);
    const link = `https://teams.microsoft.com/l/channel/${encodeURIComponent(channel)}/Alerts?groupId=${group}`;
    const saved = await page.request.put(`/api/plugins/${pluginJson.id}/resources/teams/${team.id}`, {
      data: { channel: link },
    });
    expect(saved.ok(), await saved.text()).toBeTruthy();

    await page.goto(`/a/${pluginJson.id}/settings?team=${team.id}`);
    const drawer = page.getByRole('dialog');
    await drawer.getByLabel('Add a tag').fill(tag.name);
    await page.getByRole('option', { name: tag.name }).click();
    // Added with Unhealthy Once; Degraded at every change
    await drawer.getByRole('radio', { name: 'Every change' }).nth(1).check({ force: true });
    await drawer.getByRole('button', { name: 'Save the mentions' }).click();
    await expect(drawer.getByText('Saved').first()).toBeVisible();

    await drawer.getByRole('button', { name: 'Send a test card' }).click();
    await expect
      .poll(async () => (await fakeActivities()).filter((r) => r.channel === channel && r.kind === 'post').length)
      .toBe(1);
    const post = (await fakeActivities()).find((r) => r.channel === channel && r.kind === 'post')!;
    expect(mentionedTags(post.activity)).toEqual([]);

    const read = await page.request.get(`/api/plugins/${pluginJson.id}/resources/teams/${team.id}`);
    const { settings } = await read.json();
    expect(settings.mentions).toEqual([
      { tag: tag.id, name: tag.name, rules: { Unhealthy: 'once', Degraded: 'every' } },
    ]);
  } finally {
    await setTags();
    await team.drop();
  }
});

const group = '0b1c2d3e-4f50-4162-8394-a5b6c7d8e9f0';
const resources = `/api/plugins/${pluginJson.id}/resources`;
const channelLink = (channel: string) =>
  `https://teams.microsoft.com/l/channel/${encodeURIComponent(channel)}/Alerts?groupId=${group}`;

test('a tag is limited to a model in the Mentions box', async ({ page }) => {
  test.setTimeout(120000);
  const channel = `19:e2escope${run}@thread.tacv2`;
  const tag = { id: `dGFnLXNjb3Bl${run}`, name: `delivery-${run}` };
  const team = await makeTeam(`e2e-scope-${run}`);
  try {
    await setTags([tag]);
    const saved = await page.request.put(`${resources}/teams/${team.id}`, { data: { channel: channelLink(channel) } });
    expect(saved.ok(), await saved.text()).toBeTruthy();

    await page.goto(`/a/${pluginJson.id}/settings?team=${team.id}`);
    const drawer = page.getByRole('dialog');
    await drawer.getByLabel('Add a tag').fill(tag.name);
    await page.getByRole('option', { name: tag.name }).click();
    // Without a model the tag is for every card; pick one
    const picker = drawer.getByRole('group', { name: `Models of ${tag.name}` });
    await picker.getByRole('combobox').click();
    await page.getByRole('option', { name: 'online-shop', exact: true }).click();
    await drawer.getByRole('heading', { name: 'Mentions' }).click();
    await drawer.getByRole('button', { name: 'Save the mentions' }).click();
    await expect(drawer.getByText('Saved').first()).toBeVisible();

    const { settings } = await (await page.request.get(`${resources}/teams/${team.id}`)).json();
    expect(settings.mentions).toEqual([
      { tag: tag.id, name: tag.name, rules: { Unhealthy: 'once' }, models: ['custom/online-shop'] },
    ]);
  } finally {
    await setTags();
    await team.drop();
  }
});

test('the settings API declares a scoped mention by tag name, answers it as sent and can lock the box', async ({
  page,
}) => {
  test.setTimeout(120000);
  const channel = `19:e2eapi${run}@thread.tacv2`;
  const tag = { id: `dGFnLWFwaQ${run}`, name: `Product and Delivery ${run}` };
  const team = await makeTeam(`e2e-scopeapi-${run}`);
  const sa = await createServiceAccount(`e2e-scope-${run}`, 'Admin');
  const call = (method: string, query = '', body?: object) =>
    fetch(`${grafanaURL}${resources}/settings/teams/${encodeURIComponent(team.name)}${query}`, {
      method,
      headers: { Authorization: sa.auth, 'Content-Type': 'application/json' },
      body: body && JSON.stringify(body),
    });
  try {
    await setTags([tag, { id: 'dGFnLW90aGVy', name: `other-${run}` }]);
    const body = {
      teamsChannel: channelLink(channel),
      mentions: [
        {
          // Another case than the tag's own
          tag: tag.name.toUpperCase(),
          models: [{ name: 'online-shop', source: 'custom' }],
          unhealthy: 'once',
          degraded: 'every',
        },
      ],
    };
    const put = await call('PUT', '', body);
    expect(put.status, await put.text()).toBe(200);
    // Answered as sent, so a provider's plan shows no change
    expect(await (await call('GET')).json()).toEqual(body);
    const { settings } = await (await page.request.get(`${resources}/teams/${team.id}`)).json();
    expect(settings.mentions).toEqual([
      { tag: tag.id, name: tag.name, rules: { Unhealthy: 'once', Degraded: 'every' }, models: ['custom/online-shop'] },
    ]);

    // A name that fits no tag changes nothing and says so
    const bad = await call('PUT', '', { mentions: [{ tag: 'nobody', unhealthy: 'once' }] });
    expect(bad.status).toBe(400);
    expect((await bad.json()).message).toContain('nobody');

    // Locked: the box says so and can't be edited
    expect((await call('PUT', '?lock=true', body)).status).toBe(200);
    await page.goto(`/a/${pluginJson.id}/settings?team=${team.id}`);
    const drawer = page.getByRole('dialog');
    await expect(drawer.getByText('Provisioned').first()).toBeVisible();
    await expect(drawer.getByRole('button', { name: 'Save the mentions' })).toHaveCount(0);
    await expect(drawer.getByRole('radio', { name: 'Every change' }).first()).toBeDisabled();
  } finally {
    await call('DELETE');
    await setTags();
    await sa.drop();
    await team.drop();
  }
});
