/**
 * A model's settings and ownership (docs/contributing/design/model-ownership.md) as the model's settings drawer and the model lists read and save
 * them through the app's resources (pkg/app models.go): GET and PUT model?id=<model ID> (the alerts source of an Azure
 * Monitor health model, Notifications, and the subscriptions) and POST model/owner?id=
 * (take, release, set the owner). One Grafana team owns a model; the owner's team admins and Grafana Admins change
 * its settings and subscriptions (a team that acts on entities gets their cards; one that follows gets a read-only copy,
 * not built yet); a model posts unless Notifications is switched off, owner or not.
 */
import { appResource, getResource, postResource, putResource } from './resource';
import { urlUtil } from '@grafana/data';

/**
 * One model's entry in the operations (GET operations `models`, by model ID in lower case): its settings and its
 * ownership. None: the defaults (Azure alerts, no owner, notifications on).
 */
export interface ModelSettings {
  /** `grafana`, else Azure's alert rules. */
  alertsSource?: string;
  /** On unless set off, whoever owns the model. */
  notifications?: boolean;
  /** The Grafana team ID that owns the model. */
  owner?: string;
  /** The teams the owner subscribed, by team ID. */
  subscriptions?: Record<string, Subscription>;
  /** Who changed the settings or subscriptions last, and what. */
  lastChange?: Change;
  /** Who took, removed or set the owner last, and what. */
  ownerChange?: Change;
  /** When the model was first missing from a complete model list: no source lists it any more. */
  missingSince?: string;
}

/** What a team does for a model: `assigned` (Acts on) gets the card instead of the owner, with Acknowledge, Mute and Resolve; `following` (Follows) a read-only copy of it. */
export type SubscriptionKind = 'assigned' | 'following';

/** What lets a followed copy start (an open copy gets every update): everything, Unhealthy only, commitments only. */
export type FollowFilter = 'all' | 'unhealthy' | 'commitments';

export const FOLLOW_FILTERS: Array<{ value: FollowFilter; label: string }> = [
  { value: 'all', label: 'All' },
  { value: 'unhealthy', label: 'Unhealthy only' },
  { value: 'commitments', label: 'Commitments only' },
];

/** One team's subscription to a model: its kind and the entities it covers (exactly these). */
export interface Subscription {
  kind: SubscriptionKind;
  entities: string[];
  /** Follows only: the model, entities added later included (entities is then empty). */
  all?: boolean;
  /** Follows only: what lets a copy start. */
  filter?: FollowFilter;
  /** A Teams channel ID for this model's cards or copies instead of the team's channel. */
  channel?: string;
  /** When the owner last changed it. */
  at?: string;
}

/** Who changed a model or a team last (login), when, and what ("notifications off"). */
export interface Change {
  by: string;
  at: string;
  what: string;
}

/** GET model?id=. */
export interface ModelDetails {
  id: string;
  /** The revision of the model's document: a save sends it back, and is refused (409) if what it replaces changed since. */
  rev: number;
  settings: Pick<ModelSettings, 'alertsSource' | 'notifications'>;
  /** The owner team's ID; none: the model has no owner. */
  owner?: string;
  subscriptions: Record<string, Subscription>;
  /** Who changed the settings or subscriptions last. */
  lastChange?: Change;
  /** Who took, removed or set the owner last: only those actions write it. */
  ownerChange?: Change;
  /** May change the settings and subscriptions, and remove the owner (release). */
  canEdit: boolean;
  /** May set or reset the owner (Grafana Admins). */
  canSet: boolean;
  /** The settings the settings file manages, read-only on the page: owner, notifications, alertsSource. */
  provisioned?: string[];
  /** The IDs of the teams whose subscription the settings file manages. */
  provisionedTeams?: string[];
  /** The settings among them, and the teams, that the settings API locked. */
  provisionedApi?: string[];
  provisionedTeamsApi?: string[];
}

/**
 * PUT model?id=: each part optional, so the page's boxes save on their own, and each names only what it changes:
 * the settings it sets (with `expect`, their values as the page read them) or one team's subscription row.
 */
export interface ModelSave {
  /** The revision the page read (ModelDetails.rev). */
  rev?: number;
  alertsSource?: string;
  notifications?: boolean;
  expect?: Pick<ModelSave, 'alertsSource' | 'notifications'>;
  /** Sets one team's subscription (value), or ends it (null); expect is the row as the page read it. */
  subscription?: { team: string; value: Subscription | null; expect: Subscription | null };
}

/** POST model/owner?id=: take for a team (its admins), release (the owner's admins), set a team or reset (Admins). */
export interface OwnerAction {
  action: 'take' | 'release' | 'set';
  team?: string;
  /** The revision the page read and the owner it showed ('' none). */
  rev?: number;
  expectOwner?: string;
}

const MODEL_URL = appResource('model');

export function readModel(id: string): Promise<ModelDetails> {
  return getResource<ModelDetails>(MODEL_URL, { id });
}

export function saveModel(id: string, s: ModelSave): Promise<ModelDetails> {
  return putResource<ModelDetails>(`${MODEL_URL}?${urlUtil.toUrlParams({ id })}`, s);
}

export function ownerAction(id: string, a: OwnerAction): Promise<ModelDetails> {
  return postResource<ModelDetails>(`${MODEL_URL}/owner?${urlUtil.toUrlParams({ id })}`, a);
}

/** The settings as they apply: unset values are the defaults. */
export function effective(s: ModelDetails['settings'] | undefined): Required<ModelDetails['settings']> {
  return {
    alertsSource: s?.alertsSource?.toLowerCase() === 'grafana' ? 'grafana' : 'azure',
    notifications: s?.notifications ?? true,
  };
}

/** A model's entry in the operations' models (its ID compared ignoring case). */
export function modelEntry(models: Record<string, ModelSettings> | undefined, modelId: string): ModelSettings {
  return models?.[modelId.toLowerCase()] ?? {};
}

/** A viewer's place in a model: its owner, subscribed to some of its entities, or neither. */
export type ModelRole = 'owner' | 'subscribed';

/** The viewer's role in the model through their teams (the owner first). */
export function roleIn(m: ModelSettings, mine: string[]): ModelRole | undefined {
  if (m.owner && mine.includes(m.owner)) {
    return 'owner';
  }
  if (Object.keys(m.subscriptions ?? {}).some((t) => mine.includes(t))) {
    return 'subscribed';
  }
  return undefined;
}

/** The owned entities a model no longer has (its entity IDs), for the model page's warning. */
export function missingEntities(entities: string[], ids: string[] | undefined): string[] {
  return ids ? entities.filter((e) => !ids.includes(e)) : [];
}

/** The later of two changes (the model list's Last change: settings or owner). */
export function laterChange(a: Change | undefined, b: Change | undefined): Change | undefined {
  if (!a || !b) {
    return a ?? b;
  }
  return new Date(b.at).getTime() > new Date(a.at).getTime() ? b : a;
}

/** "notifications off by admin, 1 Nov 19:58": the last change under a box. */
export function lastChangeText(c: Change | undefined): string | undefined {
  if (!c) {
    return undefined;
  }
  const at = new Date(c.at);
  const when = isNaN(at.getTime())
    ? ''
    : `, ${at.toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })} ${at.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' })}`;
  return `${c.what} by ${c.by}${when}`;
}

/** "All", "Unhealthy only", "Commitments only": what lets a copy start. */
export function filterText(f?: FollowFilter): string {
  return FOLLOW_FILTERS.find((x) => x.value === (f ?? 'all'))?.label ?? 'All';
}

/** "Unhealthy only", "Commitments only"; nothing for everything: the filter's words when it narrows the copies. */
export function narrowText(f?: FollowFilter): string {
  return f && f !== 'all' ? filterText(f) : '';
}

/** A Follows relation in words: what it covers, the filter, and its own channel. */
export function followText(s: Subscription | undefined, entityLabel: (id: string) => string = (id) => id): string {
  if (!s) {
    return '';
  }
  const covers = s.all ? 'All entities' : s.entities.map(entityLabel).join(', ') || 'No entities chosen';
  return [covers, narrowText(s.filter), s.channel && 'own channel'].filter(Boolean).join(' \u00b7 ');
}
