import { test as setup, expect } from '@playwright/test';
import pluginJson from '../src/plugin.json';

// A frame's column by its name (the frames come as schema fields and parallel value arrays)
function column(frame: { schema: { fields: Array<{ name: string }> }; data: { values: string[][] } }, name: string) {
  const i = frame.schema.fields.findIndex((f) => f.name === name);
  expect(i, `the frame has a ${name} column`).toBeGreaterThanOrEqual(0);
  return frame.data.values[i];
}

// A fresh Grafana (CI's, or a new database) is ready later than its health check says: the app makes its service
// account and installs its dashboards on its first request, and the custom models' evaluator needs a first round
// before the models list them, and the first alert of a custom model fires after that. The specs start when all have
// happened.
setup('the app and the custom models are ready', async ({ request }) => {
  setup.setTimeout(120000);
  const wanted = ['custom/testdata-demo', 'custom/testdata-states'];
  const query = (queryType: string, modelId?: string) =>
    request.post('/api/ds/query', {
      data: {
        queries: [{ refId: 'A', datasource: { uid: 'azxmod-healthmodels-datasource' }, queryType, modelId }],
        from: 'now-1h',
        to: 'now',
      },
    });
  await expect(async () => {
    const teams = await request.get(`/api/plugins/${pluginJson.id}/resources/teams`);
    expect(teams.ok(), 'the app answers its teams resource').toBeTruthy();
    const list = await query('modelList');
    expect(list.ok(), 'the datasource answers a model list').toBeTruthy();
    const ids = column((await list.json()).results.A.frames[0], 'value');
    for (const id of wanted) {
      expect(ids, 'the model list has the custom models').toContain(id);
      const graph = await query('graph', id);
      expect(graph.ok(), `${id} has a graph`).toBeTruthy();
      expect((await graph.json()).results.A.error, `${id} has a graph`).toBeUndefined();
    }
    // The first alert has fired: the Alerts page reads the alerts of the models whose status counts some, and until
    // then says no alert is firing and waits for its refresh
    const status = (await (await query('modelStatus')).json()).results.A.frames[0];
    const row = column(status, 'id').indexOf('custom/testdata-states');
    expect(Number(column(status, 'Active alerts')[row]), 'custom/testdata-states has an alert firing').toBeGreaterThan(
      0
    );
  }).toPass({ timeout: 110000, intervals: [1000, 2000, 5000] });
});
