/**
 * The Teams channel ID out of what someone pastes: the ID itself (19:…@thread.tacv2), or the channel's link from
 * Teams (… > Copy link: https://teams.microsoft.com/l/channel/19%3A…%40thread.tacv2/<name>?groupId=…, also on
 * teams.cloud.microsoft), whose path carries the ID URL-encoded. The backend has the same rules (teamschannel.go).
 */
export function teamsChannelId(input: string): string {
  const value = input.trim();
  const match = value.match(/\/l\/channel\/([^/?#]+)/);
  if (!match) {
    return value;
  }
  try {
    return decodeURIComponent(match[1]);
  } catch {
    return match[1];
  }
}

/** The Teams team (its group's ID) a pasted channel link names, '' for an ID or a link without one. */
export function teamsTeamId(input: string): string {
  const value = input.trim();
  if (!/^https?:\/\//i.test(value)) {
    return '';
  }
  try {
    const g = new URL(value).searchParams.get('groupId') ?? '';
    return /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(g) ? g : '';
  } catch {
    return '';
  }
}

const CHANNEL_ID = /^19:[^/\s@]+@thread\.(tacv2|skype)$/;
const LINK_HOSTS = ['teams.microsoft.com', 'teams.cloud.microsoft'];

/** A pasted channel, checked: its ID ('' for nothing), or what is wrong with it. */
export type ParsedChannel = { id: string; error?: undefined } | { id?: undefined; error: string };

export function parseTeamsChannel(input: string): ParsedChannel {
  const value = input.trim();
  if (!value) {
    return { id: '' };
  }
  const bad = {
    error: `The Teams channel “${value}” is neither a channel link (in Teams: the channel’s … menu > Copy link) nor a channel ID like 19:…@thread.tacv2.`,
  };
  if (/^https?:\/\//i.test(value)) {
    let url: URL;
    try {
      url = new URL(value);
    } catch {
      return bad;
    }
    if (!LINK_HOSTS.includes(url.hostname) || !url.pathname.startsWith('/l/channel/')) {
      return bad;
    }
  }
  const id = teamsChannelId(value);
  return CHANNEL_ID.test(id) ? { id } : bad;
}
