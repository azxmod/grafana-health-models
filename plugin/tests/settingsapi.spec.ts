import { test, expect, sharedState } from './fixtures';
import { stamp } from './helpers/ids';
import { createServiceAccount } from './helpers/users';
import pluginJson from '../src/plugin.json';

// The settings API (docs/reference/settings-api.md): called with a service account token of the Admin role, it declares a team's
// settings and a model's owner and notifications by name. The pages show what it set and keep it editable; with
// ?lock=true they show the lock and refuse a change (423, naming the API); DELETE stops managing and leaves the
// values. A Viewer's token is refused. The team, the service accounts and the model's owner and notifications are put
// back at the end, so no other spec sees them; it changes what other specs read (a model's owner), so it holds the
// shared state.
sharedState();

const run = stamp();
const teamName = `e2e-api-${run}`;
const model = 'custom/testdata-cycle';
const modelName = 'testdata-cycle';
const grafanaURL = process.env.GRAFANA_URL || 'http://localhost:3000';
const resources = `/api/plugins/${pluginJson.id}/resources`;
const appURL = `/a/${pluginJson.id}`;
const admin = `Basic ${Buffer.from('admin:admin').toString('base64')}`;

async function grafana(method: string, path: string, body?: object, auth = admin) {
  const r = await fetch(`${grafanaURL}${path}`, {
    method,
    headers: { Authorization: auth, 'Content-Type': 'application/json' },
    body: body && JSON.stringify(body),
  });
  return { status: r.status, text: await r.text() };
}

test('the settings API declares a team and a model by name, and the pages show it', async ({ page }) => {
  test.setTimeout(5 * 60_000);
  const made = await grafana('POST', '/api/teams', { name: teamName });
  expect(made.status, made.text).toBe(200);
  const teamId: number = JSON.parse(made.text).teamId;
  const editor = await createServiceAccount(`e2e-api-admin-${run}`, 'Admin');
  const viewer = await createServiceAccount(`e2e-api-viewer-${run}`, 'Viewer');
  const api = (method: string, path: string, body?: object, auth = editor.auth) =>
    grafana(method, `${resources}/settings/${path}`, body, auth);
  const team = `teams/${encodeURIComponent(teamName)}`;
  const modelPath = `models/${modelName}?source=custom`;
  const before = JSON.parse((await grafana('GET', `${resources}/model?id=${encodeURIComponent(model)}`)).text) as {
    owner?: string;
    settings: { notifications?: boolean };
  };
  try {
    // Only Admins: a Viewer's token is refused
    expect((await api('GET', 'teams', undefined, viewer.auth)).status).toBe(403);

    // A team: created by the PUT, answered as sent, read back the same, and repeated without a change
    const body = { slackChannel: 'C0123456789', email: ['oncall@example.com'] };
    const put = await api('PUT', team, body);
    expect(put.status, put.text).toBe(200);
    expect(JSON.parse(put.text)).toEqual(body);
    expect(JSON.parse((await api('GET', team)).text)).toEqual(body);
    const rev = JSON.parse((await grafana('GET', `${resources}/teams/${teamId}`)).text);
    expect(rev.settings.lastChange.by).toMatch(/^sa-1-e2e-api-admin-/);
    expect((await api('PUT', team, body)).status).toBe(200);
    expect(JSON.parse((await grafana('GET', `${resources}/teams/${teamId}`)).text).rev).toBe(rev.rev);

    // Without the lock the team's page shows the values and keeps them editable
    await page.goto(`${appURL}/settings?team=${teamId}`);
    const drawer = page.getByRole('dialog');
    await expect(drawer.getByRole('textbox', { name: 'Slack channel' })).toHaveValue('C0123456789');
    await expect(drawer.getByRole('textbox', { name: 'Slack channel' })).toBeEnabled();
    await expect(page.getByTestId('provisioned-box')).toHaveCount(0);

    // With ?lock=true the box says so, the rows have a lock named for the API, and a page's save is refused (423)
    expect((await api('PUT', `${team}?lock=true`, body)).status).toBe(200);
    await page.reload();
    await expect(page.getByTestId('provisioned-box').first()).toBeVisible({ timeout: 30_000 });
    await expect(drawer.getByTestId('provisioned')).toHaveCount(2);
    await expect(drawer.getByLabel('Locked by the settings API').first()).toBeVisible();
    await expect(drawer.getByRole('textbox', { name: 'Slack channel' })).toBeDisabled();
    await expect(drawer.getByRole('textbox', { name: 'Teams channel' })).toBeEnabled();
    const refused = await grafana('PUT', `${resources}/teams/${teamId}`, { slack: 'C9999999999' });
    expect(refused.status).toBe(423);
    expect(JSON.parse(refused.text).message).toContain('settings API');
    // The API's own change passes; the next PUT without the flag lets the pages in again
    expect((await api('PUT', `${team}?lock=true`, { ...body, slackChannel: 'C0123456780' })).status).toBe(200);
    expect((await api('PUT', team, { ...body, slackChannel: 'C0123456780' })).status).toBe(200);
    const editable = await grafana('PUT', `${resources}/teams/${teamId}`, { slack: 'C0123456789' });
    expect(editable.status, editable.text).toBe(200);
    // A change made on the page is what GET answers next: the drift a provider finds
    expect(JSON.parse((await api('GET', team)).text).slackChannel).toBe('C0123456789');

    // A model, by name (a name must fit one model: the source says which): its owner and notifications, locked
    const declared = { owner: teamName, notifications: false };
    const model1 = await api('PUT', `${modelPath}&lock=true`, declared);
    expect(model1.status, model1.text).toBe(200);
    expect(JSON.parse(model1.text)).toEqual(declared);
    expect(JSON.parse((await api('GET', modelPath)).text)).toEqual(declared);
    await page.goto(`${appURL}/models/${encodeURIComponent(model)}?tab=settings`);
    await expect(page.getByTestId('provisioned-box').first()).toBeVisible({ timeout: 30_000 });
    await expect(page.getByLabel('Owner team')).toBeDisabled();
    await expect(page.getByRole('switch', { name: 'Post alert cards' })).toBeDisabled();
    const release = await grafana('POST', `${resources}/model/owner?id=${encodeURIComponent(model)}`, {
      action: 'release',
    });
    expect(release.status).toBe(423);
    expect(JSON.parse(release.text).message).toContain('settings API');
    expect(JSON.parse((await api('GET', 'models')).text).map((m: { name: string }) => m.name)).toContain(modelName);

    // DELETE stops managing: GET says so, the values stay, the pages can change them
    expect((await api('DELETE', modelPath)).status).toBe(204);
    expect((await api('GET', modelPath)).status).toBe(404);
    const kept = JSON.parse((await grafana('GET', `${resources}/model?id=${encodeURIComponent(model)}`)).text);
    expect(kept.owner).toBeTruthy();
    expect(kept.provisioned ?? []).toHaveLength(0);
    expect((await api('DELETE', team)).status).toBe(204);
    const stays = JSON.parse((await grafana('GET', `${resources}/teams/${teamId}`)).text);
    expect(stays.settings.slack).toBe('C0123456789');
    // A team that doesn't exist, and a model no source lists, are not found
    expect((await api('PUT', 'teams/No%20such%20team', {})).status).toBe(404);
    expect((await api('PUT', 'models/no-such-model', { notifications: true })).status).toBe(404);
  } finally {
    await api('DELETE', modelPath);
    await api('DELETE', team);
    const owner = before.owner ? { action: 'set', team: before.owner } : { action: 'release' };
    await grafana('POST', `${resources}/model/owner?id=${encodeURIComponent(model)}`, owner);
    await grafana('PUT', `${resources}/model?id=${encodeURIComponent(model)}`, {
      notifications: before.settings.notifications ?? true,
    });
    await grafana('DELETE', `/api/teams/${teamId}`);
    await editor.drop();
    await viewer.drop();
  }
});
