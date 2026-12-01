import { APIRequestContext } from '@playwright/test';

import { test, expect } from './fixtures';

// A nesting entity with nothing of its own and the entity (or model root) it nests are one card: the nested entity's name
// and resource, the nesting entity's name as a second label, a mark for an entity of another model.
// custom/portal: "Identity provider" nests "App service" of custom/storefront; custom/shared-nesting: three sites that
// nest the root of shared-checks.

type Row = Record<string, unknown>;

const graphRows = async (request: APIRequestContext, model: string, expandNested?: string): Promise<Row[]> => {
  const res = await request.post('/api/ds/query', {
    data: {
      queries: [
        {
          refId: 'A',
          datasource: { uid: 'azxmod-healthmodels-datasource' },
          queryType: 'graph',
          modelId: model,
          ...(expandNested ? { expandNested } : {}),
        },
      ],
      from: 'now-1h',
      to: 'now',
    },
  });
  expect(res.ok()).toBeTruthy();
  const frame = (await res.json()).results.A.frames[0];
  const names: string[] = frame.schema.fields.map((f: { name: string }) => f.name);
  const values: unknown[][] = frame.data.values;
  return (values[0] ?? []).map((_, i) => Object.fromEntries(names.map((n, c) => [n, values[c][i]])));
};

test('the graph query folds the nesting entity into the nested one, open or closed', async ({ request }) => {
  for (const expand of ['failing', 'all']) {
    const rows = await graphRows(request, 'custom/portal', expand);
    const identity = rows.filter((r) => r.id === 'identity');
    expect(identity).toHaveLength(1);
    expect(identity[0]).toMatchObject({
      title: 'Identity provider',
      shows: 'App service',
      folds: 'identity|storefront-app',
      nestedModel: 'custom/storefront',
      nestedEntity: 'storefront-app',
      resourceType: 'App Service',
      kind: 'own',
    });
    // no second card of the same name
    expect(rows.filter((r) => r.title === 'App service' || r.shows === 'App service')).toHaveLength(1);
  }
});

test('a nested model nested by its root is folded too, its entities hang from the card', async ({ request }) => {
  const rows = await graphRows(request, 'custom/shared-nesting', 'failing');
  const sites = rows.filter((r) => ['north', 'south', 'east'].includes(String(r.id)));
  expect(sites.map((r) => [r.title, r.shows, r.folds])).toEqual([
    ['North site', 'Shared checks', 'north'],
    ['South site', 'Shared checks', 'south'],
    ['East site', 'Shared checks', 'east'],
  ]);
  expect(rows.filter((r) => r.parentKey === 'north').map((r) => r.id)).toEqual([
    'north|reachable',
    'north|slow',
    'north|down',
  ]);
});

test('a graph that is not expanded has the entities as they are', async ({ request }) => {
  const rows = await graphRows(request, 'custom/portal');
  expect(rows.find((r) => r.id === 'identity')).toMatchObject({ title: 'Identity provider', shows: '', folds: '' });
});

test('portal: one App service card with the nesting entity as its second label; the card picks, the mark opens storefront', async ({
  gotoPage,
  page,
}) => {
  await gotoPage(`/models/${encodeURIComponent('custom/portal')}`);
  const cards = page.getByTestId('model-graph').getByTestId('health-graph-card');
  await expect(cards.filter({ hasText: 'Customer portal' })).toHaveCount(1);
  const card = cards.filter({ hasText: 'App service' });
  await expect(card).toHaveCount(1);
  await expect(card).toContainText('Identity provider');
  await expect(card.getByTestId('nested-entity-mark')).toHaveCount(1);
  await expect(cards.filter({ hasText: 'Identity provider' })).toHaveCount(1);
  await card.click();
  await expect.poll(() => new URL(page.url()).searchParams.get('entity')).toBe('identity');
  await card.getByTestId('nested-entity-mark').click();
  await expect.poll(() => decodeURIComponent(new URL(page.url()).pathname)).toContain('/models/custom/storefront');
  await expect.poll(() => new URL(page.url()).searchParams.get('entity')).toBe('storefront-app');
});

test('shared-nesting: three Shared checks cards named by their sites, the nested entities under North', async ({
  gotoPage,
  page,
}) => {
  await gotoPage(`/models/${encodeURIComponent('custom/shared-nesting')}`);
  const cards = page.getByTestId('model-graph').getByTestId('health-graph-card');
  const checks = cards.filter({ hasText: 'Shared checks' });
  await expect(checks).toHaveCount(3);
  for (const site of ['North site', 'South site', 'East site']) {
    await expect(checks.filter({ has: page.getByText(site, { exact: true }) })).toHaveCount(1);
  }
  await expect(checks.getByTestId('nested-entity-mark')).toHaveCount(3);
  for (const name of ['Reachable', 'Slow', 'Down']) {
    await expect(cards.filter({ hasText: name })).toHaveCount(1);
  }
});

test('a folded card lists the nested entity: its row opens into the signals, the Signals tab names the entity', async ({
  gotoPage,
  page,
}) => {
  await gotoPage(`/models/${encodeURIComponent('custom/portal')}?entity=identity`);
  // the row that carries the nested model opens into the nested entity's signals
  await page.getByRole('button', { name: 'Expand App service' }).click();
  await expect(page.getByText('Error rate', { exact: true })).toBeVisible();
  await page.getByRole('tab', { name: 'Signals' }).click();
  await expect(page.getByTestId('signal-row').filter({ hasText: 'App service · Error rate' })).toHaveCount(1);
  await expect(page.getByTestId('signal-row').filter({ hasText: 'App service · p95 latency' })).toHaveCount(1);
});

test('an old link naming the nested entity picks the folded card', async ({ gotoPage, page }) => {
  await gotoPage(
    `/models/${encodeURIComponent('custom/portal')}?entity=${encodeURIComponent('identity|storefront-app')}`
  );
  const graph = page.getByTestId('model-graph');
  const card = graph.getByTestId('health-graph-card').filter({ hasText: 'App service' });
  await expect(card).toHaveCount(1);
  // the entity's box under the graph is the nested entity's
  await expect(page.getByText('Resource type', { exact: true }).first()).toBeVisible();
  await expect(page.getByText('App Service', { exact: true }).first()).toBeVisible();
});
