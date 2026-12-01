import { appResource, getResource, postForm } from '../../resource';

import { Mute } from '../../components/AppConfig/posting';

/** The app's handle resource (pkg/features/resolve handle.go): an alert with an open card, to mute or resolve. */
export interface HandleTeam {
  /** The Grafana team's ID; follow: it is the team's followed copy. */
  team: string;
  follow?: boolean;
  /** The team's card key: the mute resource's card parameter. */
  card: string;
  canMute: boolean;
}

export interface HandleState {
  modelId: string;
  model: string;
  entity: string;
  commitment: string;
  severity?: string;
  /** The state it raised (Unhealthy, Degraded). */
  state?: string;
  /** The Azure alert Acknowledge acts on, when the card has one. */
  azureAlertId?: string;
  /** The Azure alert was acknowledged. */
  acknowledged?: boolean;
  /** When it fired (ms). */
  fired?: number;
  /** The teams that got the card. */
  teams: HandleTeam[];
  /** An admin of a team that got the card, or a Grafana Admin. */
  canResolve: boolean;
  /** The same people: an alert is muted for every team that got its card. */
  canMute: boolean;
  /** The alert's mute when every team that got it has it muted. */
  mute?: Omit<Mute, 'card'>;
  /** How many of the teams that got the alert have it muted: some of them is partly muted. */
  mutedTeams?: number;
  message?: string;
  warning?: string;
}

/** An alert with an open card, by its model and entity name, and a card key to open it by. */
export interface HandleItem {
  modelId: string;
  entity: string;
  card: string;
  /** Every team that got the alert has it muted; the Azure alert was acknowledged (the rows' status). */
  muted?: boolean;
  acknowledged?: boolean;
  /** The alert has no open card because it was closed for a reason ("paused", "removed", "off", "gone", "noalert"); card is empty then. */
  ended?: string;
}

export type HandleOption = 'mute' | 'resolve';

const HANDLE_URL = appResource('handle');

export function listHandles(): Promise<HandleItem[]> {
  return getResource<HandleItem[]>(HANDLE_URL);
}

export function readHandle(card: string): Promise<HandleState> {
  return getResource<HandleState>(HANDLE_URL, { card });
}

/** Closes the alert's card for every team that got it, with an optional reason (the thread says it). */
export function resolveAlert(card: string, reason?: string): Promise<HandleState> {
  const form = { card, action: 'resolve', reason: (reason ?? '').trim() };
  return postForm<HandleState>(HANDLE_URL, form);
}

/** The open alert of a row, by its model and entity name (case ignored). */
export function handleItemOf(items: HandleItem[], modelId: string, entityName: string): HandleItem | undefined {
  const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase();
  return items.find((i) => same(i.modelId, modelId) && same(i.entity, entityName));
}

/** The row of an alert in the list, by its model and entity name (case ignored): the card to open its drawer by. */
export function handleCardOf(items: HandleItem[], modelId: string, entityName: string): string | undefined {
  const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase();
  return items.find((i) => same(i.modelId, modelId) && same(i.entity, entityName))?.card;
}

/** The option a link preselects: Resolve only when asked for, else Mute. */
export function optionOf(value: string | null): HandleOption {
  return value === 'resolve' ? 'resolve' : 'mute';
}

/** What an alert's row is in the address (`?alert=`): its model, entity and when it fired. */
export function alertKey(a: { modelId: string; entityName: string; fired: number }): string {
  return `${a.modelId}|${a.entityName}|${a.fired}`;
}

const MUTE_URL = appResource('mute');

/** Mutes the alert for every team that got its card (the mute resource's scope=alert), for a duration, with a reason. */
export function muteAlert(card: string, duration: string, reason?: string): Promise<HandleState> {
  return postForm<HandleState>(MUTE_URL, {
    card,
    scope: 'alert',
    action: 'mute',
    for: duration,
    reason: (reason ?? '').trim(),
  });
}

/**
 * Ends the alert's mute for every team. seen is the start of the mute the drawer showed: another one standing now is a
 * conflict (409), nothing is ended.
 */
export function unmuteAlert(card: string, seen?: string): Promise<HandleState> {
  return postForm<HandleState>(MUTE_URL, { card, scope: 'alert', action: 'unmute', ...(seen ? { seen } : {}) });
}
