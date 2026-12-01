import { APIRequestContext } from '@playwright/test';

import { test, expect } from './fixtures';

// A model nested in several places of one opened graph is drawn in full once; the other places are one card marked
// Shared that moves to the full copy. custom/shared-nesting: three sites that all nest shared-checks (Reachable, Slow, Down).

const model = 'custom/shared-nesting';

/** The graph query's nodes: the ids, and for each the entity that holds the full copy of the model it nests ('' for none). */
const graphNodes = async (request: APIRequestContext) => {
  const res = await request.post('/api/ds/query', {
    data: {
      queries: [
        {
          refId: 'A',
          datasource: { uid: 'azxmod-healthmodels-datasource' },
          queryType: 'graph',
          modelId: model,
          expandNested: 'failing',
        },
      ],
      from: 'now-1h',
      to: 'now',
    },
  });
  expect(res.ok()).toBeTruthy();
  const frame = (await res.json()).results.A.frames[0];
  const col = (name: string): string[] => {
    const i = frame.schema.fields.findIndex((f: { name: string }) => f.name === name);
    return frame.data.values[i];
  };
  const ids = col('id');
  const sharedWith = col('sharedWith');
  return { ids, sharedWith, marked: ids.filter((_: string, i: number) => sharedWith[i]) };
};

test('the shared model is drawn once, the other sites say Nested and the full copy Shared, and a click goes to the full copy', async ({
  gotoPage,
  page,
  request,
}) => {
  const { marked, sharedWith, ids } = await graphNodes(request);
  const holder = sharedWith[ids.indexOf(marked[0])];
  await gotoPage(`/models/${encodeURIComponent(model)}`);
  const graph = page.getByTestId('model-graph');
  const cards = graph.getByTestId('health-graph-card');
  // The full copy: one card for each entity of shared-checks
  for (const name of ['Reachable', 'Slow', 'Down']) {
    await expect(cards.filter({ hasText: name }).filter({ hasNotText: 'site' })).toHaveCount(1);
  }
  await expect(cards.filter({ hasText: 'site' })).toHaveCount(3);
  // Two of the three sites are closed and marked
  await expect(graph.getByTestId('nested-badge')).toHaveCount(2);
  await expect(graph.getByTestId('shared-badge')).toHaveCount(1);
  const shared = cards.filter({ has: page.getByTestId('nested-badge') });
  await expect(shared).toHaveCount(2);
  // A click on either goes to the entity that holds the full copy
  for (const card of [shared.first(), shared.last()]) {
    await card.click();
    await expect.poll(() => new URL(page.url()).searchParams.get('entity')).toBe(holder);
    await page.goto(page.url().replace(/[?&]entity=[^&]*/, ''));
    await expect(graph.getByTestId('nested-badge')).toHaveCount(2);
  }
});

test('the graph query marks the closed sites with the entity that holds the full copy', async ({ request }) => {
  const { ids, sharedWith, marked } = await graphNodes(request);
  expect(marked).toHaveLength(2);
  const holder = ids.filter((id: string) => id.includes('|'))[0].split('|')[0];
  expect(marked).not.toContain(holder);
  for (const id of marked) {
    expect(sharedWith[ids.indexOf(id)]).toBe(holder);
  }
  // shared-checks' three entities exist once, all under the holder
  expect(ids.filter((id: string) => id.includes('|'))).toEqual([
    `${holder}|reachable`,
    `${holder}|slow`,
    `${holder}|down`,
  ]);
});
