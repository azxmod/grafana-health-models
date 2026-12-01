import { test, expect, makeTeam, sharedState } from './fixtures';
import { takeOwner } from './helpers/owner';
import { runId } from './helpers/ids';
import { fakeURL, setRemoved } from './helpers/notify';
import pluginJson from '../src/plugin.json';

// An incident's number: made when its first card is posted, said in the alert drawer's title, found by the Alerts
// page's search box and by `?incident=`. A card of a Grafana alert on the custom TestData model is posted through
// the app's notify resource to a team of this spec that owns the model (the owner and notifications are put back, the
// team deleted, the card resolved). Changes the model's owner: runs alone among the files that do.
sharedState();
test.skip(!fakeURL, 'this Grafana does not post to the fake chat channel (GRAFANA_TEAMS_FAKE)');

const run = runId('n');
const model = 'custom/testdata-demo';
const resources = `/api/plugins/${pluginJson.id}/resources`;

test('an incident has a number that the title shows and the search box and ?incident= open', async ({
  page,
  baseURL,
}) => {
  test.setTimeout(120000);
  const entity = `e2e-number-${run}`;
  const commitment = `TEST · ${entity}`;
  const channel = `19:e2enumber${run}@thread.tacv2`;
  const team = await makeTeam(`e2e-number-${run}`);
  const request = page.request;
  let restore: (() => Promise<void>) | undefined;
  let card = '';
  try {
    restore = await takeOwner(request, model, team.id);
    expect((await request.put(`${resources}/teams/${team.id}`, { data: { channel } })).ok()).toBeTruthy();
    const now = new Date();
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
              model: 'testdata-demo',
              model_id: model,
              entity,
              commitment,
              state: 'Unhealthy',
              severity: 'Sev2',
              description: 'End-to-end test',
              fired: now.toISOString(),
              source: 'grafana',
              test: 'true',
            },
          },
        ],
      },
    });
    expect(posted.ok(), await posted.text()).toBeTruthy();

    // The incident is numbered when its card is posted: the incidents resource has the number
    const range = new URLSearchParams({
      model,
      from: new Date(now.getTime() - 3600_000).toISOString(),
      to: new Date(now.getTime() + 3600_000).toISOString(),
    });
    let number = 0;
    await expect
      .poll(async () => {
        const list: Array<{ entity: string; number?: number }> = await (
          await request.get(`${resources}/timeline/incidents?${range}`)
        ).json();
        number = list.find((i) => i.entity === entity)?.number ?? 0;
        return number;
      })
      .toBeGreaterThan(0);
    const open = (await (await request.get(`${resources}/handle`)).json()) as Array<{ entity: string; card: string }>;
    card = open.find((h) => h.entity === commitment || h.entity === entity)?.card ?? '';

    const drawer = page.getByRole('dialog');
    // The search box: a number (with or without the #) and Enter open the incident's drawer, titled with the number
    await page.goto(`/a/${pluginJson.id}/alerts`);
    await page.getByLabel('Search', { exact: true }).fill(`#${number}`);
    await page.getByLabel('Search', { exact: true }).press('Enter');
    await expect(page).toHaveURL(/\/alerts\?alert=custom%2Ftestdata-demo%7C/);
    await expect(drawer.getByRole('heading', { name: `#${number} ` })).toBeVisible();
    await expect(drawer.getByTestId('alert-timeline')).toBeVisible();

    // ?incident= does the same
    await page.goto(`/a/${pluginJson.id}/alerts?incident=${number}`);
    await expect(drawer.getByRole('heading', { name: `#${number} ` })).toBeVisible();
    await expect(page).not.toHaveURL(/incident=/);

    // A number nobody has says so
    await page.goto(`/a/${pluginJson.id}/alerts?incident=999999`);
    await expect(page.getByText('No incident has the number 999999.')).toBeVisible();
    await expect(drawer).toHaveCount(0);
  } finally {
    if (card) {
      await request.post(`${resources}/handle`, { form: { card, action: 'resolve', reason: 'e2e cleanup' } });
    }
    await restore?.();
    await setRemoved(channel, false);
    await team.drop();
  }
});
