import { test, expect, makeTeam, sharedState } from './fixtures';
import { takeOwner } from './helpers/owner';
import { runId, slackID } from './helpers/ids';
import { fakeURL, slackMessages, slackText } from './helpers/notify';
import pluginJson from '../src/plugin.json';

// The Slack card, from what the fake Slack API recorded (pkg/engine/channels/slack/slackfake): a card posted to the
// team's Slack channel, updated in place when its state changes, the change as a reply in its thread, and a Following
// copy for another team labelled "Following · read-only", without Mute or Resolve. The cards are posted through the app's
// notify resource for the custom TestData model; its owner and notifications are put back and the teams deleted.
// Changes the model's owner: runs alone among the files that do.
sharedState();
test.skip(!fakeURL, 'this Grafana does not post to the fake chat channel (GRAFANA_TEAMS_FAKE)');

const run = runId();
const model = 'custom/testdata-demo';
const resources = `/api/plugins/${pluginJson.id}/resources`;

test('a Slack card is posted, updated in place, answered in its thread and copied to a follower', async ({
  page,
  baseURL,
}) => {
  test.setTimeout(240000);
  const entity = `e2e-slack-${run}`;
  const commitment = `TEST · ${entity}`;
  const channel = slackID('C0E', run);
  const copyChannel = slackID('C0F', run);
  const owner = await makeTeam(`e2e-slack-${run}`);
  const follower = await makeTeam(`e2e-slackf-${run}`);
  const request = page.request;
  let restore: (() => Promise<void>) | undefined;
  const notify = async (state: string) => {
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
              state,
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
  };
  const mine = async (channelID: string) =>
    (await slackMessages()).filter((r) => r.channel === channelID && JSON.stringify(r.blocks).includes(commitment));
  try {
    restore = await takeOwner(request, model, owner.id);
    const saved = await request.put(`${resources}/teams/${owner.id}`, { data: { slack: channel } });
    expect(saved.ok(), await saved.text()).toBeTruthy();
    const savedCopy = await request.put(`${resources}/teams/${follower.id}`, { data: { slack: copyChannel } });
    expect(savedCopy.ok(), await savedCopy.text()).toBeTruthy();
    const follow = await request.put(`${resources}/teams/${follower.id}/follow`, {
      data: { modelId: model, subscription: { kind: 'following', all: true, filter: 'all' } },
    });
    expect(follow.ok(), await follow.text()).toBeTruthy();

    await notify('Degraded');
    await expect.poll(async () => (await mine(channel)).filter((r) => r.kind === 'post').length).toBe(1);
    const post = (await mine(channel))[0];
    expect(slackText(post)).toContain(`${commitment} is degraded`);
    expect(JSON.stringify(post.blocks)).toContain('"Mute"');

    // The copy: the same card, labelled, without the actions
    await expect.poll(async () => (await mine(copyChannel)).filter((r) => r.kind === 'post').length).toBe(1);
    const copy = (await mine(copyChannel))[0];
    expect(slackText(copy)).toContain('Following · read-only');
    expect(JSON.stringify(copy.blocks)).not.toContain('"Mute"');
    expect(JSON.stringify(copy.blocks)).not.toContain('"Resolve"');

    // A change of state edits the same message and adds a line to its thread
    await notify('Unhealthy');
    await expect
      .poll(async () => (await mine(channel)).some((r) => r.kind === 'update' && slackText(r).includes('is unhealthy')))
      .toBeTruthy();
    await expect
      .poll(async () => (await slackMessages()).filter((r) => r.kind === 'reply' && r.threadTs === post.ts).length)
      .toBeGreaterThan(0);
    expect(
      (await mine(channel)).filter((r) => r.kind === 'post'),
      'the card was updated, not posted again'
    ).toHaveLength(1);
    const reply = (await slackMessages()).find((r) => r.kind === 'reply' && r.threadTs === post.ts)!;
    expect(slackText(reply)).toContain('Unhealthy');
  } finally {
    await request
      .put(`${resources}/teams/${follower.id}/follow`, { data: { modelId: model, subscription: null } })
      .catch(() => undefined);
    await restore?.();
    await owner.drop();
    await follower.drop();
  }
});
