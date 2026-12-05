import { test, expect, makeTeam } from './fixtures';
import { runId } from './helpers/ids';
import pluginJson from '../src/plugin.json';

// A team's stored subscription to a model no source lists: the Models box names it by the last segment of its ID with
// the full ID on hover, never the raw path. The Not found mark comes only once the plugin has judged the model gone from
// a complete model list (an hourly pass this spec can't wait for), so the second test hands the page the stamp the
// pass leaves, and removes the row through the real save.
const run = runId();
const resources = `/api/plugins/${pluginJson.id}/resources`;
const gone = `/subscriptions/00000000-0000-0000-0000-000000000000/resourcegroups/e2e-rg/providers/microsoft.cloudhealth/healthmodels/hm-e2e-gone-${run}`;
const goneName = `hm-e2e-gone-${run}`;

async function followGone(page: import('@playwright/test').Page, teamId: string) {
  const channel = `19:e2egone${run}@thread.tacv2`;
  const set = await page.request.put(`${resources}/teams/${teamId}`, { data: { channel } });
  expect(set.ok(), await set.text()).toBeTruthy();
  const sub = await page.request.put(`${resources}/model?id=${encodeURIComponent(gone)}`, {
    data: { subscription: { team: teamId, value: { kind: 'following', all: true, filter: 'all' }, expect: null } },
  });
  expect(sub.ok(), await sub.text()).toBeTruthy();
}

test('a model nobody lists is named by the end of its ID, with the ID on hover', async ({ page }) => {
  test.setTimeout(120000);
  const team = await makeTeam(`e2e-gone-${run}`);
  try {
    await followGone(page, team.id);
    await page.goto(`/a/${pluginJson.id}/settings?team=${team.id}`);
    const drawer = page.getByRole('dialog');
    const row = drawer.getByTestId('relation-row').filter({ hasText: 'Follows' });
    await expect(drawer.getByText(goneName, { exact: true })).toBeVisible();
    await expect(drawer.getByText(gone)).toHaveCount(0);
    await expect(row.locator(`[title="${gone}"]`)).toHaveCount(1);
    // Not judged gone yet: no mark
    await expect(drawer.getByText('Not found')).toHaveCount(0);
  } finally {
    await team.drop();
  }
});

test('a model judged gone is marked Not found and its subscription removed', async ({ page }) => {
  test.setTimeout(120000);
  const team = await makeTeam(`e2e-goneremove-${run}`);
  try {
    await followGone(page, team.id);
    await page.route(new RegExp(`resources/teams/${team.id}$`), async (route) => {
      if (route.request().method() !== 'GET') {
        return route.fallback();
      }
      const res = await route.fetch();
      const d = await res.json();
      d.missing = (d.subscriptions as Array<{ modelId: string }>)
        .map((s) => s.modelId)
        .filter((id) => id === gone.toLowerCase() || id === gone);
      return route.fulfill({ response: res, json: d });
    });
    await page.goto(`/a/${pluginJson.id}/settings?team=${team.id}`);
    const drawer = page.getByRole('dialog');
    await expect(drawer.getByText('Not found')).toBeVisible();
    await drawer.getByRole('button', { name: `Remove ${goneName}` }).click();
    await page.getByRole('dialog').last().getByRole('button', { name: 'Remove', exact: true }).click();
    await expect(drawer.getByText(goneName, { exact: true })).toHaveCount(0);
    const { subscriptions } = await (await page.request.get(`${resources}/teams/${team.id}`)).json();
    expect(subscriptions).toEqual([]);
  } finally {
    await team.drop();
  }
});
