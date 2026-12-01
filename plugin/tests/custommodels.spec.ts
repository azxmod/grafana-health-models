import { test, expect, sharedState } from './fixtures';
import { stamp } from './helpers/ids';
import { createServiceAccount } from './helpers/users';
import pluginJson from '../src/plugin.json';

// The custom models API (docs/reference/custom-models-api.md): called with a service account token of the Admin role, PUT makes a
// model that the Models page lists and the datasource answers a graph for; a model of the folder is refused (423); an
// invalid model is 400; DELETE takes it away. The service account and the model are removed at the end. A model in the
// list changes what other specs read, so it holds the shared state.
sharedState();

const run = stamp();
const name = `e2e-api-${run}`;
const id = `custom/${name}`;
const grafanaURL = process.env.GRAFANA_URL || 'http://localhost:3000';
const resources = `/api/plugins/${pluginJson.id}/resources`;
const admin = `Basic ${Buffer.from('admin:admin').toString('base64')}`;

async function grafana(method: string, path: string, body?: object, auth = admin) {
  const r = await fetch(`${grafanaURL}${path}`, {
    method,
    headers: { Authorization: auth, 'Content-Type': 'application/json' },
    body: body && JSON.stringify(body),
  });
  return { status: r.status, text: await r.text(), etag: r.headers.get('etag') };
}

const definition = (n: string) => ({
  apiVersion: 'healthmodels.azxmod.github.io/v1',
  kind: 'HealthModel',
  name: n,
  entities: [
    { name: n },
    {
      name: 'web',
      signals: [
        {
          name: 'latency',
          datasource: { type: 'grafana-testdata-datasource', uid: 'testdata' },
          query: { scenarioId: 'random_walk', min: 0, max: 0.5 },
          evaluationRules: { unhealthyRule: { operator: 'GreaterThan', threshold: 1 } },
        },
      ],
    },
  ],
  relationships: [{ parent: n, child: 'web' }],
});

test('a model made through the API is listed, answers a graph query and is deleted', async ({ gotoPage, page }) => {
  test.setTimeout(3 * 60_000);
  const sa = await createServiceAccount(`e2e-api-models-${run}`, 'Admin');
  const auth = sa.auth;
  const api = (method: string, path: string, body?: object, a = auth) =>
    grafana(method, `${resources}/custom-models/${path}`, body, a);
  const query = async (queryType: string) =>
    (
      await page.request.post('/api/ds/query', {
        data: {
          queries: [{ refId: 'A', datasource: { uid: 'azxmod-healthmodels-datasource' }, queryType, modelId: id }],
          from: 'now-1h',
          to: 'now',
        },
      })
    ).json();
  const viewer = await createServiceAccount(`e2e-api-models-viewer-${run}`, 'Viewer');
  const viewerAuth = viewer.auth;
  try {
    // A Viewer's token is refused; so is a model the folder provisions
    expect((await api('GET', name, undefined, viewerAuth)).status).toBe(403);
    const folder = await api('PUT', 'testdata-demo', definition('testdata-demo'));
    expect(folder.status, folder.text).toBe(423);

    // An invalid model is 400 with the parser's errors and stores nothing
    const bad = await api('PUT', name, { ...definition(name), entities: [{ name, bogus: 1 }] });
    expect(bad.status, bad.text).toBe(400);
    expect(JSON.parse(bad.text).errors[0]).toContain('bogus');
    expect((await api('GET', name)).status).toBe(404);

    // PUT makes it, GET answers the same, a stale save is 409 and the same model again is no change
    const put = await api('PUT', name, definition(name));
    expect(put.status, put.text).toBe(200);
    expect(JSON.parse((await api('GET', name)).text)).toEqual(JSON.parse(put.text));
    expect((await api('PUT', `${name}?rev=0`, { ...definition(name), tenant: 'other' })).status).toBe(409);
    expect((await api('PUT', name, definition(name))).etag).toBe(put.etag);

    // The Models page lists it, and the datasource answers its graph with its entities
    await expect(async () => {
      await gotoPage('/models');
      // The model has no commitment, so only All lists it
      await page.getByRole('radio', { name: 'All' }).click({ force: true });
      await expect(page.getByRole('link', { name: `Open ${name}`, exact: true })).toBeVisible({ timeout: 5000 });
    }).toPass({ timeout: 90_000 });
    await expect(async () => {
      const graph = await query('graph');
      expect(graph.results.A.error).toBeUndefined();
      const titles = graph.results.A.frames[0].data.values[0] as string[];
      expect(titles).toEqual(expect.arrayContaining([name, 'web']));
    }).toPass({ timeout: 90_000 });

    // DELETE takes it away from the list and from the datasource
    expect((await api('DELETE', name)).status).toBe(204);
    expect((await api('GET', name)).status).toBe(404);
    await expect(async () => {
      const list = await query('modelList');
      expect(list.results.A.frames[0].data.values.flat()).not.toContain(id);
    }).toPass({ timeout: 90_000 });
  } finally {
    await api('DELETE', name);
    await sa.drop();
    await viewer.drop();
  }
});
