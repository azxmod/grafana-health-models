import { test, expect, makeTeam, openFilters, sharedState } from './fixtures';
import { takeOwner } from './helpers/owner';
import { runId } from './helpers/ids';
import { fakeURL } from './helpers/notify';
import pluginJson from '../src/plugin.json';

// The Open cards view of Alerts lists the cards still open in a channel. A card of a Grafana alert on the custom
// TestData model is posted through the app's notify resource to a team of this spec that owns the model (the owner and
// notifications are put back, the team deleted). Resolving it from the drawer takes it off the list. Changes the
// model's owner: runs alone among the files that do.
sharedState();
test.skip(!fakeURL, 'this Grafana does not post to the fake chat channel (GRAFANA_TEAMS_FAKE)');

const run = runId();
const model = 'custom/testdata-demo';
const resources = `/api/plugins/${pluginJson.id}/resources`;

test('an open card is listed with its team and mode, opens the alert drawer and leaves when resolved', async ({
  gotoPage,
  page,
  baseURL,
}) => {
  test.setTimeout(180000);
  const entity = `e2e-open-${run}`;
  const commitment = `TEST · ${entity}`;
  const team = await makeTeam(`e2e-open-${run}`);
  const request = page.request;
  let restore: (() => Promise<void>) | undefined;
  try {
    restore = await takeOwner(request, model, team.id);
    expect(
      (await request.put(`${resources}/teams/${team.id}`, { data: { channel: `19:e2eopen${run}@thread.tacv2` } })).ok()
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

    await gotoPage(`/alerts?tab=open-cards&team=${team.id}`);
    // The model's own alerts may have a card of this team too: look at this one's row. Where email is set up, the team's
    // members get an email card of the same alert (a row of its own, Email): this is the Teams one
    const rows = page.getByTestId('open-card-row').filter({ hasText: commitment }).filter({ hasText: 'Teams' });
    await expect(rows).toHaveCount(1);
    const row = rows.first();
    await expect(row).toContainText(commitment);
    await expect(row).toContainText('testdata-demo');
    await expect(row).toContainText(team.name);
    await expect(row).toContainText('Teams');
    await expect(row.getByTestId('mode-label')).toHaveText('Owner');

    // A click opens the alert drawer with Mute | Resolve; Resolve closes the card, and the list says so
    await row.click();
    const drawer = page.getByRole('dialog');
    await expect(drawer.getByText(commitment, { exact: false }).first()).toBeVisible();
    await drawer.getByRole('radio', { name: 'Resolve' }).check({ timeout: 10000 });
    await expect(drawer.getByText('Closes the card for every team that got it.')).toBeVisible();
    await drawer.getByRole('button', { name: 'Resolve', exact: true }).click();
    await expect(drawer.getByText('Done', { exact: true })).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(rows).toHaveCount(0);
  } finally {
    await restore?.();
    await team.drop();
  }
});

test('a filter that matches no card says so in one line', async ({ gotoPage, page }) => {
  // testdata-states has no owner, so no card of it is ever open
  await gotoPage(`/alerts?tab=open-cards&model=${encodeURIComponent('custom/testdata-states')}`);
  await expect(page.getByTestId('open-cards-empty')).toHaveText('No open cards');
  await expect(page.getByTestId('open-card-row')).toHaveCount(0);
});

test('Open cards has the filter row of the other views: Search, Team, Filters with Model, Clear', async ({
  gotoPage,
  page,
}) => {
  await gotoPage('/alerts?tab=open-cards');
  await expect(page.getByRole('textbox', { name: 'Search', exact: true })).toBeVisible();
  await expect(page.getByRole('combobox', { name: 'Team', exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Clear filters' })).toBeDisabled();
  await openFilters(page);
  await expect(page.getByRole('combobox', { name: 'Model', exact: true })).toBeVisible();
  await page.keyboard.press('Escape');
  // A search that matches no card says so, and Clear brings the list back
  await page.getByRole('textbox', { name: 'Search', exact: true }).fill('zzz-no-such-card');
  await expect(page.getByTestId('open-cards-empty')).toHaveText('No open cards');
  await page.getByRole('button', { name: 'Clear filters' }).click();
  await expect(page).not.toHaveURL(/q=/);
});

test('an open "can\'t read" card is a row of its own: title and cause, a drawer with the timeline and nothing to handle', async ({
  gotoPage,
  page,
  baseURL,
}) => {
  test.setTimeout(180000);
  const team = await makeTeam(`e2e-readerr-${run}`);
  const request = page.request;
  let restore: (() => Promise<void>) | undefined;
  const notice = (status: 'firing' | 'resolved') => ({
    status,
    externalURL: `${baseURL}/`,
    alerts: [
      {
        status,
        startsAt: new Date(Date.now() - 60000).toISOString(),
        endsAt: status === 'resolved' ? new Date().toISOString() : '0001-01-01T00:00:00Z',
        annotations: { Error: 'AADSTS7000215: invalid client secret' },
        labels: { alertname: 'DatasourceError', test: 'true' },
      },
    ],
  });
  try {
    restore = await takeOwner(request, model, team.id);
    expect(
      (await request.put(`${resources}/teams/${team.id}`, { data: { channel: `19:e2eerr${run}@thread.tacv2` } })).ok()
    ).toBeTruthy();
    const posted = await request.post(`${resources}/notify`, { data: notice('firing') });
    expect(posted.ok(), await posted.text()).toBeTruthy();

    await gotoPage(`/alerts?tab=open-cards&team=${team.id}`);
    const rows = page.getByTestId('open-card-row').filter({ hasText: "Can't read Azure" }).filter({ hasText: 'Teams' });
    await expect(rows).toHaveCount(1);
    const row = rows.first();
    await expect(row).toContainText("Grafana can't sign in to Azure");
    await expect(row).toContainText(team.name);
    await expect(row.getByTestId('mode-label')).toHaveText('Owner');

    // The search finds it by its cause
    await page.getByPlaceholder('Search open cards').fill('sign in');
    await expect(rows).toHaveCount(1);

    await row.click();
    const drawer = page.getByRole('dialog');
    await expect(drawer.getByRole('heading', { name: "Can't read Azure" })).toBeVisible();
    await expect(drawer.getByText('the card closes when the reads work again')).toBeVisible();
    await expect(drawer.getByRole('radio', { name: 'Resolve' })).toHaveCount(0);
    await expect(drawer.getByText('Posted').first()).toBeVisible({ timeout: 15000 });

    // A reload (or a link) with ?card= opens the open card's drawer as an open one, not as a closed card
    await page.reload();
    const again = page.getByRole('dialog');
    await expect(again.getByRole('heading', { name: "Can't read Azure" })).toBeVisible();
    await expect(again.getByText('the card closes when the reads work again')).toBeVisible();
    await expect(again.getByText('Recovered', { exact: true })).toHaveCount(0);
    await page.keyboard.press('Escape');

    // It closes when the reads work again
    expect((await request.post(`${resources}/notify`, { data: notice('resolved') })).ok()).toBeTruthy();
    await gotoPage(`/alerts?tab=open-cards&team=${team.id}`);
    await expect(rows).toHaveCount(0);
  } finally {
    await request.post(`${resources}/notify`, { data: notice('resolved') });
    await restore?.();
    await team.drop();
  }
});
