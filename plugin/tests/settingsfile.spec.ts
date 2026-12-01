import { existsSync, rmSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import type { Page } from '@playwright/test';

import { test, expect, sharedState } from './fixtures';
import { stamp } from './helpers/ids';
import pluginJson from '../src/plugin.json';

// The settings file: a file of this spec's own in the Grafana's settings folder (stack/settings, `settings_dir`) names
// a team of this run and a custom model. What it sets is refused on the pages and the API (423) and shown with the
// Provisioned badge and a lock, the other settings of the same team and model stay editable, and removing the file makes
// the settings editable again with their values kept. The file and the team are removed at the end, and the model's
// owner and notifications are put back, so no other spec sees them. It changes what other specs read (a model's owner),
// so it holds the shared state.
sharedState();

const run = stamp();
const teamName = `e2e-settings-${run}`;
const model = 'custom/testdata-cycle';
const modelName = 'testdata-cycle';
const dir = join(__dirname, '../../stack/settings');
const file = join(dir, `e2e-settings-${run}.yaml`);
const resources = `/api/plugins/${pluginJson.id}/resources`;
const appURL = `/a/${pluginJson.id}`;

async function json(page: Page, path: string) {
  const r = await page.request.get(`${resources}/${path}`);
  expect(r.ok(), await r.text()).toBeTruthy();
  return r.json();
}

test('the settings file locks what it sets, leaves the rest editable and lets go when it is removed', async ({
  page,
}) => {
  test.skip(!existsSync(dir), "this Grafana's settings folder isn't the repo's stack/settings");
  test.setTimeout(8 * 60_000);
  const made = await page.request.post('/api/teams', { data: { name: teamName } });
  expect(made.ok(), await made.text()).toBeTruthy();
  const teamId: number = (await made.json()).teamId;
  const before = (await json(page, `model?id=${encodeURIComponent(model)}`)) as {
    owner?: string;
    settings: { notifications?: boolean };
  };
  try {
    writeFileSync(
      file,
      `teams:\n  - name: ${teamName}\n    slackChannel: C0123456789\nmodels:\n  - name: ${modelName}\n    source: custom\n    owner: ${teamName}\n    notifications: false\n`
    );
    // Applied within the folder's rescan (10 s) and the model list's read (a minute)
    await expect(async () => {
      expect((await json(page, `teams/${teamId}`)).provisioned ?? []).toContain('slack');
      expect((await json(page, `model?id=${encodeURIComponent(model)}`)).provisioned ?? []).toContain('owner');
    }).toPass({ timeout: 150_000, intervals: [3000] });
    const team = await json(page, `teams/${teamId}`);
    expect(team.settings.slack).toBe('C0123456789');
    expect(team.settings.lastChange.by).toBe('settings file');

    // The team's drawer: a Provisioned badge on the box, a lock on the Slack row, its field disabled, the others free
    await expect(async () => {
      await page.goto(`${appURL}/settings?team=${teamId}`);
      await expect(page.getByTestId('provisioned-box').first()).toBeVisible({ timeout: 5000 });
    }).toPass({ timeout: 90_000 });
    const drawer = page.getByRole('dialog');
    await expect(drawer.getByTestId('provisioned')).toHaveCount(1);
    await expect(drawer.getByRole('textbox', { name: 'Slack channel' })).toBeDisabled();
    await expect(drawer.getByRole('textbox', { name: 'Teams channel' })).toBeEnabled();
    await expect(drawer.getByRole('textbox', { name: 'Email to' })).toBeEnabled();

    // The API refuses a managed setting with 423 and a message, and saves another one of the same team
    const refused = await page.request.put(`${resources}/teams/${teamId}`, { data: { slack: 'C9999999999' } });
    expect(refused.status()).toBe(423);
    expect((await refused.json()).message).toContain('settings file');
    const free = await page.request.put(`${resources}/teams/${teamId}`, { data: { email: ['e2e@example.com'] } });
    expect(free.ok(), await free.text()).toBeTruthy();

    // The model's settings: the owner and Post alert cards locked, with the badge; releasing the owner is refused
    await page.goto(`${appURL}/models/${encodeURIComponent(model)}?tab=settings`);
    await expect(page.getByTestId('provisioned-box').first()).toBeVisible({ timeout: 30_000 });
    await expect(page.getByLabel('Owner team')).toBeDisabled();
    await expect(page.getByRole('switch', { name: 'Post alert cards' })).toBeDisabled();
    const release = await page.request.post(`${resources}/model/owner?id=${encodeURIComponent(model)}`, {
      data: { action: 'release' },
    });
    expect(release.status()).toBe(423);
    const notifications = await page.request.put(`${resources}/model?id=${encodeURIComponent(model)}`, {
      data: { notifications: true },
    });
    expect(notifications.status()).toBe(423);

    // Removing the file stops managing: the values stay and the settings are editable again
    rmSync(file);
    await expect(async () => {
      expect((await json(page, `teams/${teamId}`)).provisioned ?? []).toHaveLength(0);
      expect((await json(page, `model?id=${encodeURIComponent(model)}`)).provisioned ?? []).toHaveLength(0);
    }).toPass({ timeout: 150_000, intervals: [3000] });
    expect((await json(page, `teams/${teamId}`)).settings.slack).toBe('C0123456789');
    expect((await json(page, `model?id=${encodeURIComponent(model)}`)).owner).toBeTruthy();
    const edited = await page.request.put(`${resources}/teams/${teamId}`, { data: { slack: '' } });
    expect(edited.ok(), await edited.text()).toBeTruthy();
  } finally {
    rmSync(file, { force: true });
    // The team goes even when putting the model back fails or times out
    try {
      // The model as it was: its owner and its notifications switch
      await expect(async () => {
        expect((await json(page, `model?id=${encodeURIComponent(model)}`)).provisioned ?? []).toHaveLength(0);
      }).toPass({ timeout: 150_000, intervals: [3000] });
      if (!before.owner) {
        await page.request.post(`${resources}/model/owner?id=${encodeURIComponent(model)}`, {
          data: { action: 'release' },
        });
      } else {
        await page.request.post(`${resources}/model/owner?id=${encodeURIComponent(model)}`, {
          data: { action: 'set', team: before.owner },
        });
      }
      await page.request.put(`${resources}/model?id=${encodeURIComponent(model)}`, {
        data: { notifications: before.settings.notifications ?? true },
      });
    } finally {
      await page.request.delete(`/api/teams/${teamId}`);
    }
  }
});

test('a team the settings file lists that Grafana lacks is created, with its settings, and not deleted when the entry goes', async ({
  page,
}) => {
  test.skip(!existsSync(dir), "this Grafana's settings folder isn't the repo's stack/settings");
  test.setTimeout(8 * 60_000);
  const created = `e2e-created-${run}`;
  const createFile = join(dir, `e2e-created-${run}.yaml`);
  const find = async () => {
    const r = await page.request.get(`/api/teams/search?query=${encodeURIComponent(created)}`);
    return ((await r.json()).teams ?? []) as Array<{ id: number }>;
  };
  try {
    writeFileSync(createFile, `teams:\n  - name: ${created}\n    slackChannel: C0123456789\n`);
    // Made within the folder's rescan and the team list's read, then its settings are applied
    await expect(async () => {
      const teams = await find();
      expect(teams).toHaveLength(1);
      expect((await json(page, `teams/${teams[0].id}`)).provisioned ?? []).toContain('slack');
    }).toPass({ timeout: 150_000, intervals: [3000] });
    // The app is not among the new team's members
    const id = (await find())[0].id;
    const members = await (await page.request.get(`/api/teams/${id}/members`)).json();
    expect(members.map((m: { login: string }) => m.login).join(',')).not.toContain('extsvc');
    // Removing the entry leaves the team in Grafana
    rmSync(createFile);
    await expect(async () => {
      expect((await json(page, `teams/${id}`)).provisioned ?? []).toHaveLength(0);
    }).toPass({ timeout: 150_000, intervals: [3000] });
    expect(await find()).toHaveLength(1);
  } finally {
    rmSync(createFile, { force: true });
    for (const t of await find()) {
      await page.request.delete(`/api/teams/${t.id}`);
    }
  }
});
