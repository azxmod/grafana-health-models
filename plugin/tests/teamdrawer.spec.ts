import type { Page } from '@playwright/test';

import { test, expect } from './fixtures';
import { runId } from './helpers/ids';
import pluginJson from '../src/plugin.json';

// Two teams of this run (e2e-drawer-a-<run>, e2e-drawer-b-<run>), deleted at the end: a team's settings open in a
// drawer over the Models page's Teams tab, switch to the other team, ask before dropping unsaved changes, follow the URL and Back,
// and open the card's mute first.
const run = runId();
const nameA = `e2e-drawer-a-${run}`;
const nameB = `e2e-drawer-b-${run}`;
const nameC = `e2e-drawer-c-${run}`;
const teamsURL = `/api/plugins/${pluginJson.id}/resources/teams`;
// A team's cog opens its drawer; the list behind an open drawer is hidden from the accessibility graph (the drawer is
// modal), still clickable
const teamRow = (page: Page, name: string) => page.getByTestId('team-row').filter({ hasText: name });
const listLink = (page: Page, name: string) =>
  page.getByRole('link', { name: `Team settings of ${name}`, exact: true, includeHidden: true });

async function stored(page: Page, id: number) {
  const r = await page.request.get(`${teamsURL}/${id}`);
  expect(r.ok(), await r.text()).toBeTruthy();
  return r.json();
}

async function makeTeam(page: Page, name: string): Promise<number> {
  const r = await page.request.post('/api/teams', { data: { name } });
  expect(r.ok(), await r.text()).toBeTruthy();
  return (await r.json()).teamId;
}

// Grafana reads its teams at most every 30 s, so teams made a moment ago may take a reload or two to be listed
async function listed(page: Page, path: string, names: string[]) {
  await expect(async () => {
    await page.goto(`/a/${pluginJson.id}${path}`);
    for (const n of names) {
      await expect(listLink(page, n)).toBeVisible({ timeout: 4000 });
    }
  }).toPass({ timeout: 75000 });
}

test('a team drawer opens over the list, saves, asks before switching and closes', async ({ page }) => {
  test.setTimeout(120000);
  const a = await makeTeam(page, nameA);
  const b = await makeTeam(page, nameB);
  try {
    await listed(page, '/settings', [nameA, nameB]);
    const drawer = page.getByRole('dialog');
    await expect(drawer).toHaveCount(0);

    // The team's name opens the drawer and puts the team in the URL; the list stays
    await listLink(page, nameA).click();
    await expect(drawer.getByText('No channel, Workflow link or contact point: the team gets no cards')).toBeVisible();
    await expect(page).toHaveURL(new RegExp(`/settings\\?team=${a}$`));
    await expect(listLink(page, nameB)).toBeVisible();

    // A saved channel is stored, and the row behind shows it (it had no channel), without the list reloading
    const channel = `19:e2edrawer${run}@thread.tacv2`;
    const row = teamRow(page, nameA);
    await expect(row).toContainText('No channel');
    await drawer.getByRole('textbox', { name: 'Teams channel' }).fill(channel);
    const saved = page.waitForResponse(
      (r) => r.url().endsWith(`/resources/teams/${a}`) && r.request().method() === 'PUT'
    );
    await drawer.getByRole('button', { name: 'Save the notification settings' }).click();
    expect((await saved).ok()).toBeTruthy();
    await expect(drawer.getByTestId('saved-note')).toBeVisible();
    await expect(row).toContainText('Teams channel');
    await expect(row).not.toContainText('No channel');
    expect((await stored(page, a)).settings).toMatchObject({ channel });

    // An unsaved change is asked about before the drawer closes
    await drawer.getByRole('textbox', { name: 'Teams channel' }).fill(`${channel}x`);
    await drawer.getByRole('button', { name: 'Close' }).click();
    const ask = page.getByRole('dialog', { name: 'Unsaved changes' });
    await expect(ask).toBeVisible();
    await ask.getByRole('button', { name: 'Keep editing' }).click();
    await expect(ask).toHaveCount(0);
    await expect(page).toHaveURL(new RegExp(`\\?team=${a}$`));
    await drawer.getByRole('button', { name: 'Close' }).click();
    await ask.getByRole('button', { name: 'Discard' }).click();
    await expect(drawer).toHaveCount(0);
    // The discarded change was never saved
    expect((await stored(page, a)).settings).toMatchObject({ channel });

    // Another team opens with its own form; close removes the parameter
    await listLink(page, nameB).click();
    await expect(page).toHaveURL(new RegExp(`\\?team=${b}$`));
    await expect(drawer.getByRole('heading', { name: nameB })).toBeVisible();
    await expect(drawer.getByRole('textbox', { name: 'Teams channel' })).toHaveValue('');
    await drawer.getByRole('button', { name: 'Close' }).click();
    await listLink(page, nameA).click();
    await expect(page).toHaveURL(new RegExp(`\\?team=${a}$`));
    await expect(drawer.getByRole('textbox', { name: 'Teams channel' })).toHaveValue(channel);
    await drawer.getByRole('button', { name: 'Close' }).click();
    await expect(page).not.toHaveURL(/team=/);
    await expect(drawer).toHaveCount(0);
  } finally {
    await page.request.delete(`/api/teams/${a}`);
    await page.request.delete(`/api/teams/${b}`);
  }
});

test('a link with ?team= opens the drawer, and Back closes the one opened from the list', async ({ page }) => {
  test.setTimeout(120000);
  const a = await makeTeam(page, nameC);
  try {
    await listed(page, '/settings', [nameC]);
    const drawer = page.getByRole('dialog');
    await listLink(page, nameC).click();
    await expect(drawer.getByRole('heading', { name: nameC })).toBeVisible();
    await page.goBack();
    await expect(drawer).toHaveCount(0);
    await expect(page).not.toHaveURL(/team=/);

    // Opened by a link: the list is behind it, and Close replaces the entry
    await page.goto(`/a/${pluginJson.id}/settings?team=${a}`);
    await expect(drawer.getByRole('heading', { name: nameC })).toBeVisible();
    await expect(listLink(page, nameC)).toBeVisible();
    await drawer.getByRole('button', { name: 'Close' }).click();
    await expect(drawer).toHaveCount(0);
    await expect(page).toHaveURL(/\/settings$/);
  } finally {
    await page.request.delete(`/api/teams/${a}`);
  }
});
