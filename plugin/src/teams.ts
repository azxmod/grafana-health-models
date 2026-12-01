/**
 * The Grafana teams' own settings (docs/contributing/design/settings-and-ownership.md) as the frontend reads and saves them: the
 * operations' `teams`, by Grafana team ID, without their Workflow links: where a team's cards go (a Teams channel or its
 * own Workflow link), its contact point (the cards and the copies it follows also go there as Grafana alerts) and its
 * default model. Which models a team owns and which entities it is subscribed to are the
 * models' (src/models.ts); GET teams/{id} lists them for the team's drawer. The app's resources: GET teams (every Grafana
 * team and the user's place in it), GET and PUT teams/{id} (pkg/app teamsapi.go), GET contact-points (Grafana's contact points, read with the app's service
 * account, for the picker). The backend decides who may change
 * what; the pages only hide it. In the UI a Grafana team is an "owner" or subscribed to a model: "Teams" means
 * Microsoft Teams.
 */
import { appResource, getResource, postResource, putResource } from './resource';

import { formatShortTime } from './userTime';

import type { Mute } from './components/AppConfig/posting';
import type { Change, FollowFilter, Subscription, SubscriptionKind } from './models';

/** A team's settings as the backend shows them (pkg/app teamsettings.go teamShown). */
export interface TeamSettings {
  /** The Workflow link's host and first path segment, saved with it; none for a link saved before. Never the rest of the link. */
  workflowHint?: string;
  /** The environment variable the settings file read the Workflow link from. */
  workflowFrom?: string;
  /** The models its people's dashboards list first, in order: the first is what they open on. */
  defaultModels?: string[];
  /** The Teams channel ID the bot posts the team's cards to. */
  channel?: string;
  /** The Teams team the channel is in (the groupId of its link): where the tags to mention are read. */
  teamsTeam?: string;
  /** The Teams tags its cards mention, and when. */
  mentions?: Mention[];
  /** The team has its own Workflow link (a secret, never read back): its cards go through it. */
  workflowSet?: boolean;
  /** `plain`: stored unencrypted (it works); `unreadable`: the state encryption key doesn't open it (no cards go through it). */
  workflowState?: 'plain' | 'unreadable';
  /** The name of a Grafana contact point the team's cards and the copies it follows also go to, as alerts. */
  contactPoint?: string;
  /** Grafana has no contact point of that name any more: no alerts go there and the team's rule for it is removed. */
  contactPointMissing?: boolean;
  /** The addresses the team's cards are also sent to, as email from the plugin's own SMTP settings. */
  email?: string[];
  /** The team's emails also go to its members, at their Grafana email addresses (on unless the team turned it off). */
  emailMembers?: boolean;
  /** The team's only email destination is its members: no addresses, the switch on, and the plugin can send email. */
  emailViaMembers?: boolean;
  /** The ID of the Slack channel the team's cards are also posted to (the Slack app's bot). */
  slack?: string;
  /** The Entra ID group the team's members are synced from (the object ID), while the settings file or API declares it. */
  group?: string;
  /** Who changed the settings last, and what. */
  lastChange?: Change;
}

/** What a team does for a tag in a state: not at all (no rule), the first time the card reaches it, or at each change. */
export type MentionRule = 'once' | 'every';

/** A Teams tag a team's cards mention, with its rule for each state. */
export interface Mention {
  /** The chat the tag is in: absent for Teams, 'slack' for a Slack user group. */
  chat?: 'slack';
  /** The chat's ID of the tag (Graph's). */
  tag: string;
  name: string;
  rules?: Partial<Record<'Unhealthy' | 'Degraded', MentionRule>>;
  /** The IDs of the models the tag is mentioned for; none and no pattern: every card of the team. */
  models?: string[];
  /** A model name pattern (* and ?) the settings file or API gave; the page keeps it and says so. */
  match?: string;
}

/** One Grafana team on the Settings page's Teams tab. */
export interface TeamRow {
  id: string;
  name: string;
  /** None: not set up. */
  settings?: TeamSettings;
  member: boolean;
  admin: boolean;
  /** The team has a team admin; without one only Grafana Admins can set it up. */
  hasAdmin: boolean;
  /** The team admins' logins: only for the team's members and Grafana Admins; the others get adminCount. */
  admins: string[];
  adminCount: number;
  /** The number of members the team has in Grafana. */
  memberCount: number;
  deliveries: Deliveries;
}

/** A team's subscription to one model, set by the model's owner team. */
export interface TeamSubscription {
  /** The model's key (its ID in lower case). */
  modelId: string;
  /** The revision of the model's document: a follow save sends it back. */
  rev: number;
  /** The owner team's ID and name. */
  owner?: string;
  ownerName?: string;
  kind: SubscriptionKind;
  entities: string[];
  all?: boolean;
  filter?: FollowFilter;
  channel?: string;
  /** When it was last changed. */
  at?: string;
  /** The settings file manages the subscription: it is read-only here. */
  provisioned?: boolean;
  /** The settings API locked it, not the file. */
  provisionedApi?: boolean;
}

/** GET teams/{id}. */
export interface TeamDetails {
  /** The revision of the team's document (0: not set up): a save sends it back. */
  rev: number;
  id: string;
  name: string;
  settings?: TeamSettings;
  /** The keys of the models the team owns. */
  owns: string[];
  /** The keys among owns and subscriptions of the models no source lists any more (judged by a complete model list). */
  missing?: string[];
  subscriptions: TeamSubscription[];
  mutes: Mute[];
  canEdit: boolean;
  canMute: boolean;
  member: boolean;
  /** The team admins' logins (for its members and Grafana Admins) and how many there are (0: Admins only). */
  admins: string[];
  adminCount: number;
  deliveries: Deliveries;
  /** The settings the settings file manages, read-only here: defaultModels, channel, workflow, contactPoint, email, emailMembers, slack. */
  provisioned?: string[];
  /** Those among them that the settings API locked. */
  provisionedApi?: string[];
}

/**
 * PUT teams/{id}: the settings it changes ('' clears one; absent: unchanged), the Workflow link only when it changes,
 * with the revision the page read and those settings as it read them (a stale one is refused with 409).
 */
export interface TeamSave {
  rev?: number;
  expect?: {
    defaultModels?: string[];
    channel?: string;
    contactPoint?: string;
    email?: string[];
    emailMembers?: boolean;
    slack?: string;
    workflowSet?: boolean;
    mentions?: Mention[];
  };
  /** The Teams team of the channel; with a changed channel and none given, the channel's own or none. */
  teamsTeam?: string;
  /** The tags the cards mention; [] clears them; none keeps the stored ones. */
  mentions?: Mention[];
  /** The models its people's dashboards list first, in order; [] clears them; none keeps the stored ones. */
  defaultModels?: string[];
  channel?: string;
  /** A new Workflow link; none keeps the stored one. */
  workflowUrl?: string;
  removeWorkflow?: boolean;
  /** The contact point's name; "" clears it; none keeps the stored one. */
  contactPoint?: string;
  /** The email addresses; [] clears them; none keeps the stored ones. */
  email?: string[];
  /** Whether the emails also go to the team's members; none keeps the stored one. */
  emailMembers?: boolean;
  /** The Slack channel (its ID or link); "" clears it; none keeps the stored one. */
  slack?: string;
}

const TEAMS_URL = appResource('teams');

export function listTeams(): Promise<TeamRow[]> {
  return getResource<TeamRow[]>(TEAMS_URL);
}

export function readTeam(id: string): Promise<TeamDetails> {
  return getResource<TeamDetails>(`${TEAMS_URL}/${encodeURIComponent(id)}`);
}

export function saveTeam(id: string, s: TeamSave): Promise<TeamDetails> {
  return putResource<TeamDetails>(`${TEAMS_URL}/${encodeURIComponent(id)}`, s);
}

/**
 * POST teams/{id}/test: a test card through the team's Teams channel and Workflow link, or, with `email`, a test email to
 * its addresses, or, with `slack`, a test card in its Slack channel; the team with the results.
 */
export function sendTestCard(id: string, kind?: 'email' | 'slack'): Promise<TeamDetails> {
  return postResource<TeamDetails>(`${TEAMS_URL}/${encodeURIComponent(id)}/test${kind ? `?kind=${kind}` : ''}`);
}

/** PUT teams/{id}/follow: the team follows the model (the subscription) or stops following it (null). */
export function saveFollow(
  id: string,
  modelId: string,
  subscription: Subscription | null,
  /** The row as the page read it (null: there was none) and the model's revision then (none for a new row). */
  read: { expect: Subscription | null; rev?: number }
): Promise<TeamDetails> {
  return putResource<TeamDetails>(`${TEAMS_URL}/${encodeURIComponent(id)}/follow`, { modelId, subscription, ...read });
}

/** The tags of the team's Teams team (GET teams/{id}/tags), or with `?chat=slack` the Slack user groups, or why there are none. */
export interface TeamTags {
  tags: Array<{ id: string; name: string }>;
  problem?: string;
}

export function readTags(id: string, chat?: 'slack'): Promise<TeamTags> {
  return getResource<TeamTags>(`${TEAMS_URL}/${encodeURIComponent(id)}/tags${chat ? `?chat=${chat}` : ''}`);
}

/** GET contact-points: the names of Grafana's contact points. */
export function listContactPoints(): Promise<string[]> {
  return getResource<string[]>(appResource('contact-points'));
}

/** Where a team's cards go, in words. */
export function channelText(s?: TeamSettings): string {
  if (s?.workflowSet && s.workflowState !== 'unreadable') {
    return s.workflowState === 'plain' ? 'Its Workflow link (stored unencrypted)' : 'Its Workflow link';
  }
  if (s?.channel) {
    return 'Teams channel';
  }
  if (s?.slack) {
    return 'Slack channel';
  }
  if (s?.email?.length || s?.emailViaMembers) {
    return 'Email';
  }
  return s?.contactPoint ? 'Contact point' : 'No channel';
}

/** Whether the team can receive cards: it has a channel, a Workflow link or a contact point. */
export function canReceive(s?: TeamSettings): boolean {
  return !!(
    (s?.workflowSet && s.workflowState !== 'unreadable') ||
    s?.channel ||
    s?.contactPoint ||
    s?.email?.length ||
    s?.emailViaMembers ||
    s?.slack
  );
}

/** The last result of posting a team's card through one destination (the bot, the Workflow link). */
export interface Delivery {
  at: string;
  ok: boolean;
  /** The problem in plain words. */
  error?: string;
  /** What the team does about it, or whom it asks. */
  next?: string;
  /** Delivered, but without its mentions: why (stays until a message that mentions is delivered). */
  warning?: string;
}

/** A team's last deliveries by destination: "teams" (the bot) and "workflow". Absent: nothing posted there yet. */
export type Deliveries = Partial<Record<'teams' | 'workflow' | 'email' | 'slack', Delivery>>;

/** A destination's last delivery as a line ("Working since 10:42", or the problem, which starts "Failing since"); none before the first card. */
export function deliveryStatus(d?: Delivery): { ok: boolean; text: string } | undefined {
  if (!d) {
    return undefined;
  }
  if (!d.ok) {
    const when = formatShortTime(d.at);
    return { ok: false, text: `Failing since ${when}: ${d.error || "the last card wasn't accepted"}` };
  }
  const when = formatShortTime(d.at);
  return { ok: true, text: d.warning ? `Working since ${when}. ${d.warning}` : `Working since ${when}` };
}

/** What is wrong with the team's Workflow link, if anything. */
export function workflowProblem(s?: TeamSettings): string | undefined {
  switch (s?.workflowState) {
    case 'unreadable':
      return "Workflow link can't be read: enter it again.";
    case 'plain':
      return 'The Workflow link is stored unencrypted: set the state encryption key on the configuration page of AzX Health Models.';
    default:
      return undefined;
  }
}

/**
 * The default models of the teams, merged: the teams in the order given, each team's models in its own order, each
 * model once (by ID, ignoring case).
 */
export function teamDefaultModels(teams: Record<string, TeamSettings> | undefined, ids: string[]): string[] {
  const out: string[] = [];
  for (const id of ids) {
    for (const m of teams?.[id]?.defaultModels ?? []) {
      if (m && !out.some((o) => o.toLowerCase() === m.toLowerCase())) {
        out.push(m);
      }
    }
  }
  return out;
}

/** One member of a team. */
export interface TeamMember {
  login: string;
  name?: string;
  email?: string;
  admin: boolean;
  /** A team admin who is not in the Entra ID group, kept by the sync. */
  kept?: boolean;
}

/** The team's sync from an Entra ID group: the group and what the last round did. */
export interface GroupSync {
  group: string;
  /** When the last round ran; none yet when absent. */
  at?: string;
  added: number;
  removed: number;
  notSignedIn: number;
  error?: string;
  warn?: string;
}

/** GET teams/{id}/members: the members for the team's members and Grafana Admins (`hidden`: only the count). */
export interface TeamMembers {
  count: number;
  hidden?: boolean;
  members: TeamMember[];
  /** Why the members couldn't be read. */
  error?: string;
  sync?: GroupSync;
}

export function readTeamMembers(id: string): Promise<TeamMembers> {
  return getResource<TeamMembers>(`${TEAMS_URL}/${encodeURIComponent(id)}/members`);
}
