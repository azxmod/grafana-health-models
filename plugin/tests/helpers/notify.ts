// The spec helpers for what the Grafana posted: the fake chat channel (pkg/engine/channels/teams/teamsfake) and the
// fake Slack API, what they recorded and the roster. Only for a Grafana that posts there (grafanaEnv.ts sets
// FAKECHAT_URL for it); the specs that use it skip without.
export const fakeURL = process.env.FAKECHAT_URL;

export interface FakeRecord {
  seq: number;
  kind: 'post' | 'update' | 'reply' | 'workflow';
  conversation: string;
  channel?: string;
  activity: any;
}

export async function fakeActivities(): Promise<FakeRecord[]> {
  const r = await fetch(`${fakeURL}/_fake/activities`);
  if (!r.ok) {
    throw new Error(`the fake chat channel at ${fakeURL}: ${r.status}`);
  }
  return r.json();
}

/** Takes a channel out of the bot's roster (the app removed from its team), or puts it back. */
export async function setRemoved(channel: string, removed: boolean) {
  const r = await fetch(`${fakeURL}/_fake/removed`, { method: 'POST', body: JSON.stringify({ channel, removed }) });
  if (!r.ok) {
    throw new Error(`setting ${channel} removed=${removed}: ${r.status}`);
  }
}

/** Sets the tags of the fake's Teams team (a mention of any other is refused, as Teams does); [] or nothing: none known. */
export async function setTags(tags?: Array<{ id: string; name: string }>) {
  const r = await fetch(`${fakeURL}/_fake/tags`, { method: 'POST', body: tags ? JSON.stringify(tags) : '' });
  if (!r.ok) {
    throw new Error(`setting the tags: ${r.status}`);
  }
}

/** The tags a recorded card or reply mentions (its msteams.entities of type tag). */
export function mentionedTags(activity: any): Array<{ id: string; name: string }> {
  const entities: any[] = activity?.attachments?.[0]?.content?.msteams?.entities ?? [];
  return entities
    .filter((e) => e.mentioned?.type === 'tag')
    .map((e) => ({ id: e.mentioned.id, name: e.mentioned.name }));
}

/** A message the fake Slack API recorded (pkg/engine/channels/slack/slackfake): its blocks as sent. */
export interface SlackRecord {
  seq: number;
  kind: 'post' | 'update' | 'reply' | 'upload';
  channel: string;
  ts: string;
  threadTs?: string;
  text?: string;
  blocks?: any[];
}

export async function slackMessages(): Promise<SlackRecord[]> {
  const r = await fetch(`${fakeURL}/_fake/slack/messages`);
  if (!r.ok) {
    throw new Error(`the fake Slack API at ${fakeURL}: ${r.status}`);
  }
  return r.json();
}

/** All the text of a recorded Slack message's blocks, in one string. */
export function slackText(rec: SlackRecord): string {
  const parts: string[] = [];
  const walk = (v: any) => {
    if (Array.isArray(v)) {
      v.forEach(walk);
    } else if (v && typeof v === 'object') {
      if (typeof v.text === 'string') {
        parts.push(v.text);
      }
      Object.values(v).forEach(walk);
    }
  };
  walk(rec.blocks);
  return parts.join('\n');
}

/** Every `Action.OpenUrl` of a recorded card, the title and where it goes, in the card's order. */
export function openUrls(activity: any): Array<{ title: string; url: string }> {
  const found: Array<{ title: string; url: string }> = [];
  const walk = (v: any) => {
    if (Array.isArray(v)) {
      v.forEach(walk);
    } else if (v && typeof v === 'object') {
      if (v.type === 'Action.OpenUrl' && v.url) {
        found.push({ title: v.title ?? '', url: v.url });
      }
      Object.values(v).forEach(walk);
    }
  };
  walk(activity);
  return found;
}
