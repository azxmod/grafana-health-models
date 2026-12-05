import type { APIRequestContext, BrowserContext } from '@playwright/test';
import { test, expect, sharedState } from './fixtures';
import { runId } from './helpers/ids';

// Changes what other specs read: runs alone among the files that do (see sharedState)
sharedState();
import pluginJson from '../src/plugin.json';

// Two people edit the same subscription row of a model at once (docs/contributing/design/state-layout.md, "Edits at the same time"):
// the first save lands, the second is refused with a 409 that says who changed it, and its page shows what the first
// saved. The model is the custom TestData one; the team is the run's own and is deleted at the end, with its row.
const run = runId();
const model = 'custom/testdata-demo';
const resources = `/api/plugins/${pluginJson.id}/resources`;
const modelURL = `${resources}/model?id=${encodeURIComponent(model)}`;
const teamName = `e2e-conflict-${run}`;
const admin = `Basic ${Buffer.from('admin:admin').toString('base64')}`;

// The run's cleanup is an afterEach hook, which gets its own time after a timeout (a finally in the test is cut off
// with the test), and goes through a request context of its own: the test's page.request is already disposed by then.
// Every step runs, whatever the one before did.
const contexts: BrowserContext[] = [];
test.afterEach(async ({ playwright, baseURL }) => {
  for (const c of contexts.splice(0)) {
    await c.close().catch(() => undefined);
  }
  const api = await playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: admin } });
  try {
    // Every team this spec made, this run's and any a killed run left
    const found = await (await api.get('/api/teams/search?query=e2e-conflict-&perpage=100')).json();
    for (const t of found.teams ?? []) {
      await api
        .put(modelURL, { data: { subscription: { team: String(t.id), value: null, expect: null } } })
        .catch(() => undefined);
      await api.delete(`/api/teams/${t.id}`).catch(() => undefined);
    }
  } finally {
    await api.dispose();
  }
});

async function modelRev(request: APIRequestContext): Promise<number> {
  return (await (await request.get(modelURL)).json()).rev;
}

test('two people editing the same subscription row: one save lands, the other is told who changed it', async ({
  page,
  browser,
  baseURL,
}) => {
  const request = page.request;
  const created = await request.post('/api/teams', { data: { name: teamName } });
  expect(created.ok(), await created.text()).toBeTruthy();
  const teamId = String((await created.json()).teamId);
  try {
    // The team can receive cards, and has a row on the model
    const setUp = await request.put(`${resources}/teams/${teamId}`, {
      data: { channel: `19:e2e-${run}@thread.tacv2` },
    });
    expect(setUp.ok(), await setUp.text()).toBeTruthy();
    const row = await request.put(modelURL, {
      data: {
        rev: await modelRev(request),
        subscription: { team: teamId, value: { kind: 'assigned', entities: ['random-walk'] }, expect: null },
      },
    });
    expect(row.ok(), await row.text()).toBeTruthy();

    // Two people, each with a browser context of their own, open the model before either changes it
    const open = async () => {
      const context = await browser.newContext({ baseURL, extraHTTPHeaders: { Authorization: admin } });
      contexts.push(context);
      const p = await context.newPage();
      await p.goto(`/a/${pluginJson.id}/models/${encodeURIComponent(model)}?tab=settings`);
      await expect(p.getByRole('button', { name: `Edit ${teamName}` })).toBeVisible();
      return { context, page: p };
    };
    const alice = await open();
    const bob = await open();
    // Opens the team's modal, ticks the model's root (it covers everything below) or not, and saves; resolves to the save's response
    const tickAndSave = async (p: typeof page, tick: boolean) => {
      await p.getByRole('button', { name: `Edit ${teamName}` }).click();
      const modal = p.getByRole('dialog');
      if (tick) {
        await modal.getByRole('checkbox', { name: 'TestData demo' }).dispatchEvent('click');
      }
      const saved = p.waitForResponse((r) => r.url().includes('/resources/model?') && r.request().method() === 'PUT');
      await modal.getByRole('button', { name: 'Save' }).click();
      return saved;
    };

    // Alice adds the root to the team's entities and saves
    expect((await tickAndSave(alice.page, true)).status()).toBe(200);

    // Bob, still on the old row, saves it as he read it: it is not what is stored now
    const refused = await tickAndSave(bob.page, false);
    expect(refused.status()).toBe(409);
    const body = await refused.json();
    expect(body.message).toContain('was changed by admin');
    expect(body.conflict.current.subscriptions[teamId].entities).toContain('random-walk');

    // His page says so and shows what Alice saved
    await expect(bob.page.getByText('Not saved', { exact: true })).toBeVisible();
    await expect(bob.page.getByText(/was changed by admin/)).toBeVisible();
    const now = await (await request.get(modelURL)).json();
    expect(now.subscriptions[teamId].entities).toEqual(['random-walk', 'testdata-demo'].sort());
  } finally {
    // The teams are deleted in afterEach
    for (const c of contexts.splice(0)) {
      await c.close().catch(() => undefined);
    }
  }
});
