import { appResource, getResource } from '../../resource';

/** One event of an alert's timeline (the app's timeline resource, pkg/features/timeline). */
export interface TimelineEvent {
  /** When it happened (ms). */
  at: number;
  kind: string;
  /** A login, or plugin, Grafana, Azure. */
  actor: string;
  /** The Grafana team's ID, where the event belongs to one team's card. */
  team?: string;
  /** The team's name (its Grafana name now, else the one kept with the event). */
  teamName?: string;
  card?: string;
  /** The id of the tree's image at this event (`imageUrl`). */
  image?: string;
  detail?: Record<string, unknown>;
}

/** What the events say of the alert itself (the drawer of an alert with no open card shows them). */
export interface TimelineFacts {
  modelId?: string;
  commitment?: string;
  model?: string;
  severity?: string;
  /** When it fired (ms). */
  fired?: number;
  /** The incident's running number; none when the plugin never numbered it. */
  incident?: number;
  /** The alert is a "can't read" card, of no model. */
  readError?: boolean;
}

/** The incident a running number names (`?incident=`): the alert's key on the Alerts page. */
export interface FoundIncident {
  number: number;
  modelId: string;
  entity: string;
  /** When its card opened (ms). */
  fired: number;
  /** An event ended it (recovered, resolved or closed). */
  ended: boolean;
  /** The entity's display name as the events say it; none when no event has it. */
  name?: string;
  /** The alert's severity, from its events. */
  severity?: string;
}

/** The incident with the number; rejects with 404 when no incident has it. */
export function findIncident(number: number): Promise<FoundIncident> {
  return getResource<FoundIncident>(appResource('timeline/incident'), { number });
}

export interface Timeline {
  events: TimelineEvent[];
  alert: TimelineFacts;
  /** When the oldest event of any alert was recorded (ms; 0: none yet): the timelines are complete from there. */
  recordedFrom: number;
}

/** The alert a timeline is of: one of its cards, or its model, entity and when it fired (a past alert). */
export type TimelineOf = { card: string; fired?: number } | { model: string; entity: string; fired: number };

export function readTimeline(of: TimelineOf): Promise<Timeline> {
  const params: Record<string, string | number> =
    'card' in of ? { card: of.card, ...(of.fired ? { fired: of.fired } : {}) } : { ...of };
  return getResource<Timeline>(appResource('timeline'), params);
}

/** A stored tree image (the timeline's image resource); its content never changes under its id. */
export const imageUrl = (id: string) => appResource(`timeline/image?id=${encodeURIComponent(id)}`);
