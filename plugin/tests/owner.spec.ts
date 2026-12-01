import type { APIRequestContext } from '@playwright/test';
import { test, expect, sharedState } from './fixtures';
import { createUser, signedInAs } from './helpers/users';
import { runId } from './helpers/ids';

// Changes what other specs read: runs alone among the files that do (see sharedState)
sharedState();
import pluginJson from '../src/plugin.json';

// A team admin takes a model that has no owner, and releases it again. The model is the custom online shop: no other
// spec changes it. Its owner, subscriptions and notifications are put back at the end. The team has a team
// admin and a member, both Viewers, and is deleted at the end.
const run = runId();
// The tests of this file change the same model, one after the other
test.describe.configure({ mode: 'serial' });
const password = `e2e-${run}-Pass1`;
const model = 'custom/online-shop';
const modelURL = `/api/plugins/${pluginJson.id}/resources/model?id=${encodeURIComponent(model)}`;
const ownerURL = `/api/plugins/${pluginJson.id}/resources/model/owner?id=${encodeURIComponent(model)}`;

type Before = { subscriptions?: Record<string, unknown>; settings?: { notifications?: boolean } };

// Puts the model's notifications and subscription rows back as they were: rows added since go, the others are set
async function restore(request: APIRequestContext, before: Before) {
  await request.put(modelURL, { data: { notifications: before.settings?.notifications ?? true } });
  const now = (await (await request.get(modelURL)).json()).subscriptions ?? {};
  for (const team of Object.keys(now)) {
    if (!(before.subscriptions ?? {})[team]) {
      await request.put(modelURL, { data: { subscription: { team, value: null, expect: null } } });
    }
  }
  for (const [team, value] of Object.entries(before.subscriptions ?? {})) {
    await request.put(modelURL, { data: { subscription: { team, value, expect: now[team] ?? null } } });
  }
}

test('a team admin takes an unowned model and releases it; a member can not', async ({ page, browser, baseURL }) => {
  const request = page.request;
  const before = await (await request.get(modelURL)).json();
  const admin = `e2e-owner-admin-${run}`;
  const member = `e2e-owner-member-${run}`;
  const adminId = await createUser(request, admin, password);
  const memberId = await createUser(request, member, password);
  const team = await request.post('/api/teams', { data: { name: `e2e-owner-team-${run}` } });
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
    // Unowned and silent (a fresh Grafana has no owner to release)
    if (before.owner) {
      const released = await request.post(ownerURL, { data: { action: 'release' } });
      expect(released.ok(), await released.text()).toBeTruthy();
    }

    // The member can not take it, whatever the page shows
    const m = await signedInAs(browser, baseURL, member, password);
    const refused = await m.page.request.post(ownerURL, { data: { action: 'take', team: String(teamId) } });
    expect(refused.status()).toBe(403);
    await m.context.close();

    // The team admin takes it on the model page
    const a = await signedInAs(browser, baseURL, admin, password);
    await a.page.goto(`/a/${pluginJson.id}/models/${encodeURIComponent(model)}?tab=settings`);
    await expect(a.page.getByTestId('model-page-owner').getByText('No owner', { exact: true })).toBeVisible();
    // The picker offers the admin's own teams; without an owner only a Grafana Admin changes the switch
    await expect(a.page.getByRole('switch', { name: 'Post alert cards' })).toBeDisabled();
    const taken = a.page.waitForResponse((r) => r.url().includes('/model/owner') && r.request().method() === 'POST');
    await a.page.getByRole('combobox', { name: 'Owner team' }).fill(`e2e-owner-team-${run}`);
    await a.page.getByRole('option', { name: `e2e-owner-team-${run}`, exact: true }).click();
    await a.page.getByRole('button', { name: 'Save the notification settings' }).click();
    expect((await taken).ok()).toBeTruthy();
    await expect(a.page.getByRole('combobox', { name: 'Owner team' })).toHaveValue(`e2e-owner-team-${run}`);
    const owned = await (await request.get(modelURL)).json();
    expect(owned.owner).toBe(String(teamId));
    // Taking the model leaves Post alert cards as it was (on by default)
    expect(owned.settings.notifications ?? true).toBe(true);
    // The change is recorded: who and what
    expect(owned.ownerChange).toMatchObject({ by: admin });
    await expect(a.page.getByText(new RegExp(`Last change: taken for .* by ${admin}`)).first()).toBeVisible();
    // And removes it by clearing the picker, after a confirmation: unowned again
    await a.page.getByRole('button', { name: 'Clear value' }).click();
    await a.page.getByRole('button', { name: 'Save the notification settings' }).click();
    await expect(a.page.getByText(/The teams that act on entities keep their cards/)).toBeVisible();
    const gone = a.page.waitForResponse((r) => r.url().includes('/model/owner') && r.request().method() === 'POST');
    await a.page.getByRole('dialog').getByRole('button', { name: 'Remove' }).click();
    expect((await gone).ok()).toBeTruthy();
    await expect(a.page.getByTestId('model-page-owner').getByText('No owner', { exact: true })).toBeVisible();
    expect((await (await request.get(modelURL)).json()).owner).toBeFalsy();
    await a.context.close();
  } finally {
    if (before.owner) {
      await request.post(ownerURL, { data: { action: 'set', team: before.owner } });
    }
    await restore(request, before);
    await request.delete(`/api/teams/${teamId}`);
    await request.delete(`/api/admin/users/${adminId}`);
    await request.delete(`/api/admin/users/${memberId}`);
  }
});

async function makeTeam(request: APIRequestContext, name: string): Promise<number> {
  const team = await request.post('/api/teams', { data: { name } });
  expect(team.ok(), await team.text()).toBeTruthy();
  return (await team.json()).teamId;
}

// A Grafana Admin changes the owner in place (Save, Cancel), removes it after a confirmation, and sets one on a model
// without. The owner, subscriptions and notifications are put back at the end.
test('an Admin changes, removes and sets the owner on the model page', async ({ page }) => {
  const request = page.request;
  const before = await (await request.get(modelURL)).json();
  const nameA = `e2e-owner-a-${run}`;
  const nameB = `e2e-owner-b-${run}`;
  const teamA = await makeTeam(request, nameA);
  const teamB = await makeTeam(request, nameB);
  const owner = async () => (await (await request.get(modelURL)).json()).owner;
  const post = () => page.waitForResponse((r) => r.url().includes('/model/owner') && r.request().method() === 'POST');
  const choose = async (team: string) => {
    // The list is long and virtual: type the name so the option is on show
    await page.getByRole('combobox', { name: 'Owner team' }).fill(team);
    await page.getByRole('option', { name: team, exact: true }).click();
  };
  try {
    expect((await request.post(ownerURL, { data: { action: 'set', team: String(teamA) } })).ok()).toBeTruthy();
    await page.goto(`/a/${pluginJson.id}/models/${encodeURIComponent(model)}?tab=settings`);
    await expect(page.getByRole('combobox', { name: 'Owner team' })).toHaveValue(nameA);

    // A different team chosen and not saved changes nothing
    await choose(nameB);
    await expect(page.getByTestId('unsaved-note')).toBeVisible();
    expect(await owner()).toBe(String(teamA));

    // Save sets it
    const set = post();
    await page.getByRole('button', { name: 'Save the notification settings' }).click();
    expect((await set).ok()).toBeTruthy();
    expect(await owner()).toBe(String(teamB));
    await expect(page.getByText(new RegExp(`Last change: owner set to ${nameB} by admin`))).toBeVisible();

    // Clearing the picker asks before it removes the owner
    await page.getByRole('button', { name: 'Clear value' }).click();
    await page.getByRole('button', { name: 'Save the notification settings' }).click();
    await expect(page.getByText(/The teams that act on entities keep their cards/)).toBeVisible();
    await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click();
    expect(await owner()).toBe(String(teamB));
    await page.getByRole('button', { name: 'Save the notification settings' }).click();
    const removed = post();
    await page.getByRole('dialog').getByRole('button', { name: 'Remove' }).click();
    expect((await removed).ok()).toBeTruthy();
    await expect(page.getByTestId('model-page-owner').getByText('No owner', { exact: true })).toBeVisible();
    expect(await owner()).toBeFalsy();
    await expect(page.getByText(/Last change: owner removed by admin/)).toBeVisible();

    // Set an owner on a model without one
    await choose(nameA);
    const again = post();
    await page.getByRole('button', { name: 'Save the notification settings' }).click();
    expect((await again).ok()).toBeTruthy();
    expect(await owner()).toBe(String(teamA));
  } finally {
    if (before.owner) {
      await request.post(ownerURL, { data: { action: 'set', team: before.owner } });
    } else {
      await request.post(ownerURL, { data: { action: 'release' } });
    }
    await restore(request, before);
    await request.delete(`/api/teams/${teamA}`);
    await request.delete(`/api/teams/${teamB}`);
  }
});

// A team's channel for a model is set in the Edit dialog: paste a Teams channel link, then go back to the team's channel.
test('an Admin changes a subscription channel by pasting a link', async ({ page }) => {
  const request = page.request;
  const before = await (await request.get(modelURL)).json();
  const name = `e2e-channel-${run}`;
  const teamId = await makeTeam(request, name);
  const stored = async () => (await (await request.get(modelURL)).json()).subscriptions[String(teamId)];
  const id = `19:e2e${run}@thread.tacv2`;
  const link = `https://teams.microsoft.com/l/channel/${encodeURIComponent(id)}/Alerts?groupId=1&tenantId=2`;
  try {
    const teamSaved = await request.put(`/api/plugins/${pluginJson.id}/resources/teams/${teamId}`, {
      data: { channel: '19:team@thread.tacv2' },
    });
    expect(teamSaved.ok(), await teamSaved.text()).toBeTruthy();
    const subscribed = await request.put(modelURL, {
      data: {
        subscription: { team: String(teamId), value: { kind: 'assigned', entities: ['checkout'] }, expect: null },
      },
    });
    expect(subscribed.ok(), await subscribed.text()).toBeTruthy();
    // A channel of its own for a model goes through the Teams bot, which only a Grafana with the bot's settings has
    const probe = await request.put(modelURL, {
      data: {
        subscription: {
          team: String(teamId),
          value: { kind: 'assigned', entities: ['checkout'], channel: id },
          expect: { kind: 'assigned', entities: ['checkout'] },
        },
      },
    });
    test.skip(!probe.ok() && (await probe.text()).includes('needs the Teams bot'), 'the Teams bot is not set up');
    expect(probe.ok(), await probe.text()).toBeTruthy();
    await request.put(modelURL, {
      data: {
        subscription: {
          team: String(teamId),
          value: { kind: 'assigned', entities: ['checkout'] },
          expect: { kind: 'assigned', entities: ['checkout'], channel: id },
        },
      },
    });
    await page.goto(`/a/${pluginJson.id}/models/${encodeURIComponent(model)}?tab=settings`);
    await expect(page.getByText('Acts on: ', { exact: false }).first()).toBeVisible();
    await expect(page.getByText('Channel: another channel')).toHaveCount(0);

    await page.getByRole('button', { name: `Edit ${name}` }).click();
    const dialog = page.getByRole('dialog');
    await dialog.getByRole('radio', { name: 'Another' }).dispatchEvent('click');
    const input = dialog.getByRole('textbox', { name: 'Channel link or ID for this model' });
    await input.fill('not a channel');
    await expect(dialog.getByText(/neither a channel link/)).toBeVisible();
    await expect(dialog.getByRole('button', { name: 'Save' })).toBeDisabled();
    await input.fill(link);
    const saved = page.waitForResponse((r) => r.url().includes('/resources/model?') && r.request().method() === 'PUT');
    await dialog.getByRole('button', { name: 'Save' }).click();
    expect((await saved).ok()).toBeTruthy();
    expect((await stored()).channel).toBe(id);
    await expect(page.getByText('Channel: another channel')).toBeVisible();

    await page.getByRole('button', { name: `Edit ${name}` }).click();
    await page.getByRole('dialog').getByRole('radio', { name: "Team's channel" }).dispatchEvent('click');
    await page.getByRole('dialog').getByRole('button', { name: 'Save' }).click();
    await expect(page.getByText('Channel: another channel')).toHaveCount(0);
    expect((await stored()).channel).toBeUndefined();
    expect((await stored()).entities).toContain('checkout');
  } finally {
    await restore(request, before);
    await request.delete(`/api/teams/${teamId}`);
  }
});

// The drawer of a team that acts on a model: the row is read-only for the team's admins and says which team set it.
test("the team's drawer shows the models it acts on, set by their owner", async ({ gotoPage, page }) => {
  const request = page.request;
  const before = await (await request.get(modelURL)).json();
  const ownerName = `e2e-sub-owner-${run}`;
  const subName = `e2e-sub-team-${run}`;
  const ownerId = await makeTeam(request, ownerName);
  const subId = await makeTeam(request, subName);
  try {
    expect((await request.post(ownerURL, { data: { action: 'set', team: String(ownerId) } })).ok()).toBeTruthy();
    const channel = await request.put(`/api/plugins/${pluginJson.id}/resources/teams/${subId}`, {
      data: { channel: `19:e2esub${run}@thread.tacv2` },
    });
    expect(channel.ok(), await channel.text()).toBeTruthy();
    const subscribed = await request.put(modelURL, {
      data: {
        subscription: { team: String(subId), value: { kind: 'assigned', entities: ['checkout'] }, expect: null },
      },
    });
    expect(subscribed.ok(), await subscribed.text()).toBeTruthy();
    await gotoPage(`/settings?team=${subId}`);
    await expect(page.getByRole('heading', { name: 'Models' })).toBeVisible();
    await expect(page.getByText('Acts on: checkout')).toBeVisible();
  } finally {
    if (before.owner) {
      await request.post(ownerURL, { data: { action: 'set', team: before.owner } });
    } else {
      await request.post(ownerURL, { data: { action: 'release' } });
    }
    await restore(request, before);
    await request.delete(`/api/teams/${ownerId}`);
    await request.delete(`/api/teams/${subId}`);
  }
});
