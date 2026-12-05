import { createHash } from 'crypto';
import { test, expect, makeTeam, sharedState } from './fixtures';
import { takeOwner } from './helpers/owner';
import { runId } from './helpers/ids';
import { fakeActivities, fakeURL, openUrls, setRemoved } from './helpers/notify';
import pluginJson from '../src/plugin.json';

// The card's link buttons, followed from the card the fake chat channel recorded: Health model, Alert in Grafana, Mute
// (the alert's drawer) and Resolve each open the page of this card's model, team and commitment. The card of a Grafana alert on the custom
// TestData model is posted through the app's notify resource, to a team of this spec that owns the model (the owner and
// notifications are put back, the team deleted). Changes the model's owner: runs alone among the files that do.
sharedState();
test.skip(!fakeURL, 'this Grafana does not post to the fake chat channel (GRAFANA_TEAMS_FAKE)');

const run = runId();
const model = 'custom/testdata-demo';
const resources = `/api/plugins/${pluginJson.id}/resources`;
const muteKey = (group: string) => createHash('sha256').update(group).digest('hex').slice(0, 32);

test('the card buttons open the right pages for the right model, team and commitment', async ({ page, baseURL }) => {
  test.setTimeout(180000);
  const entity = `e2e-links-${run}`;
  const commitment = `TEST · ${entity}`;
  const channel = `19:e2elinks${run}@thread.tacv2`;
  const team = await makeTeam(`e2e-links-${run}`);
  const request = page.request;
  let restore: (() => Promise<void>) | undefined;
  try {
    restore = await takeOwner(request, model, team.id);
    expect(
      (await request.put(`${resources}/teams/${team.id}`, { data: { channel } })).ok(),
      'the team has a channel'
    ).toBeTruthy();

    const now = new Date().toISOString();
    const posted = await request.post(`${resources}/notify`, {
      data: {
        status: 'firing',
        externalURL: `${baseURL}/`,
        alerts: [
          {
            status: 'firing',
            startsAt: now,
            endsAt: '0001-01-01T00:00:00Z',
            annotations: {},
            labels: {
              alertname: 'Health model alert: Custom health models',
              azxmod_rule: 'azxmod-healthmodels-alerts-custom',
              model: 'testdata-demo',
              model_id: model,
              entity,
              commitment,
              state: 'Unhealthy',
              severity: 'Sev2',
              description: 'End-to-end test',
              fired: now,
              source: 'grafana',
              test: 'true',
            },
          },
        ],
      },
    });
    expect(posted.ok(), await posted.text()).toBeTruthy();

    // The card is posted, then updated with its Resolve link: the last record of it has every button
    let links: Array<{ title: string; url: string }> = [];
    await expect
      .poll(async () => {
        const mine = (await fakeActivities()).filter(
          (r) => r.channel === channel || JSON.stringify(r.activity).includes(commitment)
        );
        links = mine.length ? openUrls(mine[mine.length - 1].activity) : [];
        return links.map((l) => l.title).sort();
      })
      .toEqual(expect.arrayContaining(['Alert in Grafana', 'Health model', 'Mute', 'Resolve', 'Timeline']));
    const url = (title: string) => {
      const l = links.find((x) => x.title === title);
      expect(l, `the card has a ${title} button`).toBeTruthy();
      return new URL(l!.url);
    };
    const local = (u: URL) => `${u.pathname}${u.search}`;

    // Health model: the model's page, on its Graph
    const healthModel = url('Health model');
    expect(healthModel.pathname).toBe(`/a/azxmod-healthmodels-app/models/${encodeURIComponent(model)}`);
    await page.goto(local(healthModel));
    await expect(page).toHaveURL(/\/models\/custom%2Ftestdata-demo/);
    await expect(page.getByTestId('model-graph')).toBeVisible();
    await expect(page.getByTestId('model-page-title')).toHaveText('testdata-demo');

    // Alert in Grafana: the rule that raised it
    const rule = url('Alert in Grafana');
    await page.goto(local(rule));
    await expect(page).toHaveURL(/\/alerting\/grafana\/azxmod-healthmodels-alerts-custom\/view/);
    await expect(page.getByRole('heading', { name: 'Health model alert' }).first()).toBeVisible();

    // Mute: this card's alert, in its drawer on the Alerts page
    const mute = url('Mute');
    const key = mute.searchParams.get('card');
    expect(key).toBe(muteKey(`team:${team.id}|test|${model}|${entity}`));
    await page.goto(local(mute));
    await expect(page).toHaveURL(new RegExp(`/alerts\\?handle=${key}&option=mute`));
    await expect(page.getByRole('dialog').getByText(commitment, { exact: false }).first()).toBeVisible();
    await expect(page.getByRole('dialog').getByRole('button', { name: /^Mute$/ })).toBeVisible();

    // Timeline: a button of its own, the same alert's drawer scrolled to what happened to it (fired, posted to the team)
    const timeline = url('Timeline');
    expect(timeline.searchParams.get('handle')).toBe(key);
    expect(timeline.searchParams.get('section')).toBe('timeline');
    expect(Number(timeline.searchParams.get('fired')), 'the link names the card incident').toBeGreaterThan(0);
    await page.goto(local(timeline));
    const events = page.getByRole('dialog').getByTestId('alert-timeline');
    await expect(events.locator('[data-kind="fired"]')).toBeVisible(); // (named after the state it fired in)
    await expect(events.getByText('Posted', { exact: true }).first()).toBeVisible();

    // Resolve: the signed link, for this card's commitment (not clicked: it would close the card)
    const resolve = url('Resolve');
    await page.goto(local(resolve));
    await expect(page.getByText(commitment).first()).toBeVisible();
    const state = await (await request.get(`${resources}/resolve${resolve.search}`)).json();
    expect(state).toMatchObject({ commitment, team: team.id });
  } finally {
    await restore?.();
    await setRemoved(channel, false);
    await team.drop();
  }
});
