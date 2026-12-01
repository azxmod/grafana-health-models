import { test, expect, sharedState } from './fixtures';
import { runId } from './helpers/ids';
import pluginJson from '../src/plugin.json';

// 55 Grafana teams of this run (e2e-page-<run>-NN), deleted at the end: Settings, Teams shows 50 and a Pagination
// under the list, `?page=` is the page in the URL, and a page that doesn't exist falls back to the last one.
const run = runId();

// The teams change what the other files read (the Teams tab shows 50 rows): hold the shared lock
sharedState();

test('Settings, Teams: pages of 50 with the page in the URL', async ({ page, gotoPage }) => {
  test.setTimeout(120_000);
  const request = page.request;
  const ids: number[] = [];
  // A killed run leaves its teams behind: remove them first
  const old = await request.get('/api/teams/search?name=e2e-page-&perpage=1000');
  for (const t of ((await old.json()).teams ?? []) as { id: number; name: string }[]) {
    if (t.name.startsWith('e2e-page-')) {
      await request.delete(`/api/teams/${t.id}`);
    }
  }
  try {
    for (let i = 0; i < 55; i++) {
      const r = await request.post('/api/teams', { data: { name: `e2e-page-${run}-${String(i).padStart(2, '0')}` } });
      expect(r.ok(), await r.text()).toBeTruthy();
      ids.push((await r.json()).teamId);
    }
    // The app reads Grafana's teams through a cache of 30 s: wait until it has the new ones
    await expect
      .poll(
        async () =>
          ((await (await request.get(`/api/plugins/${pluginJson.id}/resources/teams`)).json()) as unknown[]).length,
        {
          timeout: 60_000,
          intervals: [2000],
        }
      )
      .toBeGreaterThan(50);
    await gotoPage('/settings');
    const rows = page.getByTestId('team-row');
    const pager = page.getByTestId('list-pager');
    await expect(pager).toBeVisible();
    await expect(rows).toHaveCount(50);
    await expect(page).not.toHaveURL(/page=/);

    await pager.getByRole('button', { name: '2', exact: true }).click();
    await expect(page).toHaveURL(/page=2/);
    expect(await rows.count()).toBeGreaterThan(0);
    expect(await rows.count()).toBeLessThanOrEqual(50);

    // A page that isn't there is the last one
    await gotoPage('/settings?page=9');
    await expect(page).toHaveURL(/page=2/);
    await expect(pager).toBeVisible();
  } finally {
    for (const id of ids) {
      await request.delete(`/api/teams/${id}`);
    }
  }
});
