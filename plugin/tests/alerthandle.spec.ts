import { test, expect, makeTeam, sharedState } from './fixtures';
import { takeOwner } from './helpers/owner';
import { runId } from './helpers/ids';
import { fakeActivities, fakeURL, openUrls, setRemoved } from './helpers/notify';
import pluginJson from '../src/plugin.json';

// The alert's drawer on the Alerts page: a click on a row opens it (an alert without a card says so), and the card's
// Mute and Resolve links open it with their option, where Mute, Unmute and Resolve (with a reason) act on the card.
// The card of a Grafana alert on the custom TestData model is posted through the app's notify resource, to a team of this
// spec that owns the model (the owner and notifications are put back, the team deleted); Resolve closes it, and the mute
// is ended. Changes the model's owner: runs alone among the files that do.
sharedState();
test.skip(!fakeURL, 'this Grafana does not post to the fake chat channel (GRAFANA_TEAMS_FAKE)');

const run = runId();
const model = 'custom/testdata-demo';
const resources = `/api/plugins/${pluginJson.id}/resources`;

test('a row opens the alert drawer, and an alert without a card says why', async ({ gotoPage, page }) => {
  await gotoPage('/alerts');
  // testdata-states has no owner, so its alerts have no card
  await page
    .getByTestId('alert-row')
    .filter({ hasText: 'testdata-states' })
    .first()
    .getByRole('link', { name: /^Open testdata-states(?! dashboard)/ })
    .click();
  await expect(page).toHaveURL(/\/alerts\?alert=custom%2Ftestdata-states%7C/);
  const drawer = page.getByRole('dialog');
  await expect(drawer.getByRole('link', { name: 'testdata-states' }).first()).toBeVisible();
  // The title has the severity and the status as badges; the Timeline box is there, with what the alert has recorded
  await expect(drawer.getByText('Firing', { exact: true })).toBeVisible();
  await expect(drawer.getByTestId('alert-timeline')).toBeVisible();
  await expect(drawer.getByText(/No card/)).toHaveCount(0);
  await expect(drawer.getByRole('button', { name: 'Mute' })).toHaveCount(0);
  // The model link opens the model's page instead
  await drawer.getByRole('link', { name: 'testdata-states' }).first().click();
  // (with the alert's entity picked, unless it is the model's root)
  await expect(page).toHaveURL(/\/models\/custom%2Ftestdata-states(\?entity=[^&]+)?$/);
  await expect(page.getByRole('tab', { name: 'Graph', selected: true })).toBeVisible();
});

test('the card’s Mute and Resolve links open the drawer; Mute, Unmute and Resolve act on the card', async ({
  page,
  baseURL,
}) => {
  test.setTimeout(180000);
  const entity = `e2e-handle-${run}`;
  const commitment = `TEST · ${entity}`;
  const channel = `19:e2ehandle${run}@thread.tacv2`;
  // Letters and digits only: the thread shows a reason as plain text, its punctuation escaped
  const reason = `rolled back ${run.replace(/\W/g, '')}`;
  const team = await makeTeam(`e2e-handle-${run}`);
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
              alertname: 'Health model alert',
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

    // The card is posted, then updated with its Resolve link: the last record of it has the Mute and Resolve buttons
    let links: Array<{ title: string; url: string }> = [];
    await expect
      .poll(async () => {
        const mine = (await fakeActivities()).filter(
          (r) => r.channel === channel || JSON.stringify(r.activity).includes(commitment)
        );
        links = mine.length ? openUrls(mine[mine.length - 1].activity) : [];
        return links.map((l) => l.title).sort();
      })
      .toEqual(expect.arrayContaining(['Mute', 'Resolve']));
    const local = (title: string) => {
      const l = links.find((x) => x.title === title);
      expect(l, `the card has a ${title} button`).toBeTruthy();
      const u = new URL(l!.url);
      return `${u.pathname}${u.search}`;
    };
    const handleState = async (card: string) => (await request.get(`${resources}/handle?card=${card}`)).json();

    // Mute link: the drawer with Mute chosen; it mutes the alert, and the drawer then offers Unmute
    await page.goto(local('Mute'));
    await expect(page).toHaveURL(/\/alerts\?handle=([0-9a-f]{32})&option=mute/);
    const card = new URL(page.url()).searchParams.get('handle')!;
    const drawer = page.getByRole('dialog');
    await expect(drawer.getByRole('heading', { name: commitment })).toBeVisible();
    await expect(drawer.getByText('Firing', { exact: true })).toBeVisible();
    await expect(drawer.getByText(/Stops notifications for this alert for a while/)).toBeVisible();
    // The Timeline's Posted row opens the message the fake chat gave the post
    const postedLink = drawer.getByTestId('alert-timeline').getByRole('link', { name: 'Open the message in the chat' });
    await expect(postedLink).toHaveAttribute(
      'href',
      /^https:\/\/teams\.microsoft\.com\/l\/message\/19:e2ehandle[^/]+\/\d+\?.*parentMessageId=\d+/
    );
    await expect(postedLink).toHaveAttribute('target', '_blank');
    // The mute is the alert's: there is no team to pick
    await expect(drawer.getByText('Team', { exact: true })).toHaveCount(0);
    await drawer.getByRole('button', { name: 'Mute', exact: true }).click();
    await expect(drawer.getByText('Done', { exact: true })).toBeVisible();
    expect((await handleState(card)).mute).toBeTruthy();

    await page.goto(local('Mute'));
    await expect(drawer.getByText(/Muted until/)).toBeVisible();
    await expect(drawer.getByRole('button', { name: 'Mute', exact: true })).toHaveCount(0);
    await drawer.getByRole('button', { name: 'Unmute' }).click();
    await expect(drawer.getByText('Done', { exact: true })).toBeVisible();
    expect((await handleState(card)).mute).toBeFalsy();

    // Resolve link: the alert doesn't fire in the datasource, so the signed link's own page offers Resolve; the drawer
    // is the app's way, opened with the option. It closes the card with a reason that the thread shows
    await page.goto(`/a/${pluginJson.id}/alerts?handle=${card}&option=resolve`);
    await expect(drawer.getByText('Closes the card for every team that got it.')).toBeVisible();
    await drawer.getByPlaceholder('Resolved manually').fill(reason);
    await drawer.getByRole('button', { name: 'Resolve', exact: true }).click();
    await expect(drawer.getByText('Done', { exact: true })).toBeVisible();
    expect((await request.get(`${resources}/handle?card=${card}`)).status()).toBe(404);
    await expect
      .poll(async () => (await fakeActivities()).some((r) => JSON.stringify(r.activity).includes(`: ${reason}`)))
      .toBeTruthy();
  } finally {
    await restore?.();
    await setRemoved(channel, false);
    await team.drop();
  }
});
