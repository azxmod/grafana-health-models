import { test, expect, sharedState } from './fixtures';
import { runId } from './helpers/ids';
import pluginJson from '../src/plugin.json';

// Every incident has a number, posted or not: the alert of a model without an owner (nothing is
// posted) is numbered when the app's notify resource sees it, and the Alerts page opens it by its number. Leaves no data
// behind but the number itself (see the fired time below).
// The model's owner is read, so the file takes the lock of the files that change owners; with an owner the spec skips (its
// notification could post a card to the owner's channel).
sharedState();
const run = runId('u');
const model = 'custom/testdata-states';
const resources = `/api/plugins/${pluginJson.id}/resources`;

test('an incident of a model nobody owns has a number', async ({ page, baseURL }) => {
  const request = page.request;
  const settings = await (await request.get(`${resources}/model?id=${encodeURIComponent(model)}`)).json();
  test.skip(!!settings.owner, 'the model has an owner: a notification would post a card');
  const entity = `e2e-unposted-${run}`;
  const now = new Date();
  // The incident began 800 days ago, beyond every retention: the hourly prune forgets its row (its number is burned, as a
  // number given out is; the database has no other way to forget it), and no list of today shows it
  const fired = Math.floor((now.getTime() - 800 * 86400_000) / 1000) * 1000;
  const number = async (e: string, at: number): Promise<number> => {
    const res = await request.post(`${resources}/timeline/numbers`, {
      data: { model, incidents: [{ entity: e, fired: at }] },
    });
    expect(res.ok(), await res.text()).toBeTruthy();
    return ((await res.json()) as number[])[0];
  };

  // Two fresh keys around the notification: the incident's number is made in between, by the notification alone
  const before = await number(`e2e-probe-a-${run}`, fired);
  const posted = await request.post(`${resources}/notify`, {
    data: {
      status: 'firing',
      externalURL: `${baseURL}/`,
      alerts: [
        {
          status: 'firing',
          startsAt: now.toISOString(),
          endsAt: '0001-01-01T00:00:00Z',
          annotations: {},
          labels: {
            alertname: 'Health model alert',
            model: 'testdata-states',
            model_id: model,
            entity,
            commitment: `TEST · ${entity}`,
            state: 'Unhealthy',
            severity: 'Sev2',
            description: 'End-to-end test',
            fired: new Date(fired).toISOString(),
            source: 'grafana',
            test: 'true',
          },
        },
      ],
    },
  });
  expect(posted.ok(), await posted.text()).toBeTruthy();
  const after = await number(`e2e-probe-b-${run}`, fired);
  const n = await number(entity, fired);
  expect(n).toBeGreaterThan(before);
  expect(n).toBeLessThan(after);
  expect(await number(entity.toUpperCase(), fired)).toBe(n);

  // The Alerts page finds it by the number
  const found = await request.get(`${resources}/timeline/incident?number=${n}`);
  expect(found.ok()).toBeTruthy();
  expect((await found.json()).entity).toBe(entity);
  await page.goto(`/a/${pluginJson.id}/alerts?incident=${n}`);
  await expect(page.getByRole('dialog').getByRole('heading', { name: `#${n} ` })).toBeVisible();
});
