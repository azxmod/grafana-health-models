import { existsSync, rmSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import type { Page } from '@playwright/test';

import { test, expect, sharedState } from './fixtures';
import { fakeURL } from './helpers/notify';
import { stamp } from './helpers/ids';
import { createUser, grafana } from './helpers/users';
import pluginJson from '../src/plugin.json';

// Team members from an Entra ID group, against the fake Microsoft Graph that the fake chat channel serves under /graph/:
// a settings file of this spec's own gives a team of this run a group. The plugin adds the group's users it finds in
// Grafana (by email, else by login), removes the other members, keeps a team admin who is not in the group while the
// (fake) tenant still has them, removes one it lost, and counts a group user without a Grafana user as not signed in
// yet. Diagnostics says so. The file, the team, the users and the fake's groups are removed at the end. It sets the
// fake's groups, so it holds the shared state.
sharedState();

const run = stamp();
const teamName = `e2e-group-${run}`;
const group = '4c1f2a3b-5d6e-4f70-8a9b-0c1d2e3f4a5b';
const dir = join(__dirname, '../../stack/settings');
const file = join(dir, `e2e-group-${run}.yaml`);
const resources = `/api/plugins/${pluginJson.id}/resources`;
const appURL = `/a/${pluginJson.id}`;
const login = (who: string) => `e2e-gs-${run}-${who}`;

async function graph(method: string, path: string, body: unknown) {
  const r = await fetch(`${fakeURL}/_fake/graph/${path}`, { method, body: JSON.stringify(body) });
  expect(r.ok, `${method} ${path}: ${r.status}`).toBeTruthy();
}

async function members(page: Page, teamId: number): Promise<string[]> {
  const r = await page.request.get(`/api/teams/${teamId}/members`);
  expect(r.ok(), await r.text()).toBeTruthy();
  return ((await r.json()) as Array<{ login: string }>).map((m) => m.login).sort();
}

test('a team named a group by the settings file takes its members from it, keeps its admin in the tenant and says so', async ({
  page,
}) => {
  test.skip(!fakeURL, 'this Grafana does not read the fake Graph (no fake chat channel)');
  test.skip(!existsSync(dir), "this Grafana's settings folder isn't the repo's stack/settings");
  test.setTimeout(8 * 60_000);
  const users: Record<string, number> = {};
  const made = await page.request.post('/api/teams', { data: { name: teamName } });
  expect(made.ok(), await made.text()).toBeTruthy();
  const teamId: number = (await made.json()).teamId;
  try {
    for (const who of ['ann', 'bob', 'stale', 'boss', 'gone']) {
      users[who] = await createUser(page.request, login(who), 'e2e-Passw0rd!');
    }
    // Before: a plain member who isn't in the group, an admin the tenant still has, an admin it lost
    for (const who of ['stale', 'boss', 'gone']) {
      const r = await page.request.post(`/api/teams/${teamId}/members`, { data: { userId: users[who] } });
      expect(r.ok(), await r.text()).toBeTruthy();
    }
    for (const who of ['boss', 'gone']) {
      const r = await page.request.put(`/api/teams/${teamId}/members/${users[who]}`, { data: { permission: 4 } });
      expect(r.ok(), await r.text()).toBeTruthy();
    }
    // The group: ann by her mail (another case), bob by his user name only, and someone with no Grafana user
    await graph('PUT', 'groups', {
      [group]: [
        { id: '1', mail: `${login('ann')}@EXAMPLE.com`, userPrincipalName: 'ann@corp.example' },
        { id: '2', mail: '', userPrincipalName: login('bob') },
        { id: '3', mail: `nobody-${run}@example.com`, userPrincipalName: `nobody-${run}@example.com` },
      ],
    });
    await graph('PUT', 'users', [
      { id: '4', mail: `${login('boss')}@example.com`, userPrincipalName: 'boss@corp.example' },
    ]);
    writeFileSync(file, `teams:\n  - name: ${teamName}\n    group: ${group}\n`);

    // Synced within the folder's rescan, the team list's read and the sync's own rescan
    await expect(async () => {
      expect(await members(page, teamId)).toEqual([login('ann'), login('boss'), login('bob')].sort());
    }).toPass({ timeout: 180_000, intervals: [3000] });

    // The team's resource names the group, read-only
    const team = await (await page.request.get(`${resources}/teams/${teamId}`)).json();
    expect(team.settings.group).toBe(group);
    expect(team.provisioned ?? []).toContain('group');
    const refused = await page.request.put(`${resources}/teams/${teamId}`, { data: { email: ['e2e@example.com'] } });
    expect(refused.ok(), await refused.text()).toBeTruthy(); // the group is the only thing locked

    // Diagnostics: the result of the sync
    await page.goto(`${appURL}/diagnostics`);
    await expect(
      page.getByText(
        new RegExp(
          `Team "${teamName}": Members synced from the Entra ID group: 2 added, \\d+ removed, 1 kept as team admin, 1 not signed in yet`
        )
      )
    ).toBeVisible({ timeout: 60_000 });

    // Settings > Teams: the member count, and the drawer's Members box with the group, the last sync and the kept admin
    // The teams are read again every 30 s, so the count catches up with the sync
    let stored!: { count: number; sync: { group: string }; members: Array<{ login: string; kept?: boolean }> };
    await expect(async () => {
      stored = await (await page.request.get(`${resources}/teams/${teamId}/members`)).json();
      expect(stored.count).toBe(3);
    }).toPass({ timeout: 60_000, intervals: [3000] });
    expect(stored.sync.group).toBe(group);
    expect(stored.members.filter((m: { kept?: boolean }) => m.kept).map((m: { login: string }) => m.login)).toEqual([
      login('boss'),
    ]);
    await page.goto(`${appURL}/settings`);
    await expect(
      page.getByTestId('team-row').filter({ hasText: teamName }).getByTestId('team-members-count')
    ).toHaveText('3', { timeout: 60_000 });
    await page.goto(`${appURL}/settings?team=${teamId}`);
    const synced = page.getByTestId('team-sync');
    await expect(synced).toContainText(group, { timeout: 30_000 });
    await expect(synced).toContainText('ago');
    await expect(page.getByTestId('team-member')).toHaveCount(3);
    await expect(page.getByTestId('team-member').filter({ hasText: login('boss') })).toContainText('Kept as admin');
    await expect(page.getByTestId('team-member').filter({ hasText: login('ann') })).not.toContainText('Kept as admin');

    // Configuration > Directory: the box, provisioned (the environment's variable named) or editable
    await page.goto(`/plugins/${pluginJson.id}?page=configuration&tab=directory`);
    await expect(page.getByText('Entra ID directory')).toBeVisible({ timeout: 30_000 });
    await expect(page.getByText('Sign in with')).toBeVisible();
    if (await page.getByText('Set by provisioning').isVisible()) {
      await expect(page.getByText('GRAFANA_DIRECTORY_AUTH')).toBeVisible();
    } else {
      await expect(page.getByLabel('Directory sign-in')).toBeVisible();
    }
  } finally {
    rmSync(file, { force: true });
    await graph('PUT', 'groups', {}).catch(() => undefined);
    await graph('PUT', 'users', []).catch(() => undefined);
    await page.request.delete(`/api/teams/${teamId}`);
    for (const id of Object.values(users)) {
      await grafana('DELETE', `/api/admin/users/${id}`).catch(() => undefined);
    }
  }
});
