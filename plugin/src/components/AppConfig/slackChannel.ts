/**
 * The Slack channel ID out of what someone pastes: the ID itself (C0123456789), or the channel's link from Slack (its
 * name > Copy link: https://<workspace>.slack.com/archives/C0123456789, with a message's /p… after it). The backend has
 * the same rules (slack.go in pkg/features/teamsettings).
 */
export function slackChannelId(input: string): string {
  const value = input.trim();
  const match = value.match(/^https?:\/\/[^/]+\.slack\.com\/archives\/([A-Z0-9]+)/i);
  return match ? match[1] : value;
}
