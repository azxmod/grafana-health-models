import { test, expect, makeTeam } from './fixtures';
import { runId } from './helpers/ids';
import { fakeActivities, fakeURL, setRemoved } from './helpers/notify';
import pluginJson from '../src/plugin.json';

// The bot's roster, as Teams has it: a team without the app (or a stale channel ID) refuses the card with
// BotNotInConversationRoster. The team of this spec has a channel of its own, taken out of the fake chat channel's
// roster, so no other spec is affected; it is put back and the team deleted at the end.
test.skip(!fakeURL, 'this Grafana does not post to the fake chat channel (GRAFANA_TEAMS_FAKE)');

const run = runId();

test('a test card is refused while the app is not in the channel, explained on the team drawer, and posts once it is', async ({
  page,
}) => {
  test.setTimeout(120000);
  const name = `e2e-roster-${run}`;
  const channel = `19:e2eroster${run}@thread.tacv2`;
  const team = await makeTeam(name);
  try {
    const saved = await page.request.put(`/api/plugins/${pluginJson.id}/resources/teams/${team.id}`, {
      data: { channel },
    });
    expect(saved.ok(), await saved.text()).toBeTruthy();
    await setRemoved(channel, true);

    await page.goto(`/a/${pluginJson.id}/settings?team=${team.id}`);
    const drawer = page.getByRole('dialog');
    const send = drawer.getByRole('button', { name: 'Send a test card' });
    await send.click();
    await expect(drawer.getByText(/The AzX Health Models app isn't in this team or channel/).first()).toBeVisible();
    expect((await fakeActivities()).filter((r) => r.channel === channel)).toHaveLength(0);

    // The app is added to the team: the same button posts
    await setRemoved(channel, false);
    await send.click();
    await expect
      .poll(async () => (await fakeActivities()).filter((r) => r.channel === channel && r.kind === 'post').length)
      .toBe(1);
    await expect(drawer.getByText(/The AzX Health Models app isn't in this team or channel/)).toHaveCount(0);
  } finally {
    await setRemoved(channel, false);
    await team.drop();
  }
});
