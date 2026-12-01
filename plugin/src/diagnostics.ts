import { dateTimeFormat } from '@grafana/data';
import { appResource, getResource } from './resource';

import { configUrl, modelUrl, teamSettingsUrl } from './routes';
import { userTimeZone } from './userTime';

export type DiagArea = 'plugin' | 'models' | 'entities';

/** The areas the backend names, in the order the filter lists them. */
export const DIAG_AREAS: Array<{ value: DiagArea; label: string }> = [
  { value: 'plugin', label: 'Plugin' },
  { value: 'models', label: 'Models' },
  { value: 'entities', label: 'Entities' },
];

/** Where a line's action goes; diagLinkUrl makes the address. */
export interface DiagLink {
  kind: 'model' | 'model-settings' | 'team' | 'settings';
  id?: string;
  label: string;
}

/** One thing AzX Health Models saw (resource GET diagnostics): facts, with where, since when and how often. */
export interface DiagLine {
  id: string;
  area: DiagArea;
  severity: 'critical' | 'error' | 'warning' | 'info';
  /** The fact in words; a time in it is {at:time} or {at:datetime}, written from `at` by readDiagnostics. */
  what: string;
  at?: string;
  /** A place that is not a model or an entity: the settings file's line ("settings.yaml:21"). */
  where?: string;
  model?: string;
  modelName?: string;
  entity?: string;
  since?: string;
  count?: number;
  link?: DiagLink;
}

export interface DiagReply {
  lines: DiagLine[];
  restricted?: boolean;
  flapChanges: number;
  problems: string[];
}

/** A line's sentence with its time in the viewer's time zone ({at:time} as 22:10, {at:datetime} as 20 Nov 23:30). */
export function whatOf(l: DiagLine, timeZone = userTimeZone()): string {
  if (!l.at) {
    return l.what;
  }
  const at = l.at;
  return l.what.replace(/\{at:(time|datetime)\}/g, (_, kind: string) =>
    dateTimeFormat(at, { timeZone, format: kind === 'time' ? 'HH:mm' : 'D MMM HH:mm' })
  );
}

/** Reads the diagnostics: all of them, or one model's; the times in the sentences are in the viewer's time zone. */
export async function readDiagnostics(model?: string): Promise<DiagReply> {
  const q = model ? `?model=${encodeURIComponent(model)}` : '';
  const reply = await getResource<DiagReply>(appResource(`diagnostics${q}`));
  return { ...reply, lines: reply.lines.map((l) => ({ ...l, what: whatOf(l) })) };
}

/** The address of a line's action. */
export function diagLinkUrl(l: DiagLink): string {
  switch (l.kind) {
    case 'model':
      return modelUrl(l.id ?? '');
    case 'model-settings':
      return modelUrl(l.id ?? '', 'settings');
    case 'team':
      return teamSettingsUrl(l.id ?? '');
    default:
      return configUrl(l.id);
  }
}

/** The lines the filters keep: an area and a model (by ID, ignoring case), either may be empty for all. */
export function filterDiagnostics(lines: DiagLine[], area?: string, model?: string): DiagLine[] {
  return lines.filter(
    (l) => (!area || l.area === area) && (!model || (l.model ?? '').toLowerCase() === model.toLowerCase())
  );
}

/** One card still open in a channel (resource GET cards): an alert's card for one team, as the Alerts page's Open cards view lists it. */
export interface OpenCard {
  /** The team's card key: the handle resource's card parameter. */
  card: string;
  modelId: string;
  model: string;
  entity: string;
  state?: string;
  severity?: string;
  team: string;
  teamName: string;
  /** A card of tools/card, not a real alert's */
  test?: boolean;
  mode: 'Owner' | 'Acts on' | 'Follows' | '';
  channel: string;
  since?: string;
  updated?: string;
  /** The "can't read" card: of no model, no alert to handle; `entity` is its title ("Can't read Azure"), `cause` why. */
  readError?: boolean;
  cause?: string;
}

export function readOpenCards(): Promise<OpenCard[]> {
  return getResource<OpenCard[]>(appResource('cards'));
}

/**
 * The cards of the models given (all when undefined), of one model ('' keeps all) and matching the search text. A "can't
 * read" card is of no model: the model filters leave it out (a chosen model drops it), and `teamOk` says whether the
 * Team filter keeps the card's own team (all when undefined).
 */
export function filterOpenCards(
  cards: OpenCard[],
  modelIds: ReadonlySet<string> | undefined,
  model: string,
  text = '',
  teamOk?: (team: string) => boolean
): OpenCard[] {
  const needle = text.trim().toLowerCase();
  return cards.filter(
    (c) =>
      (c.readError
        ? !model && (!teamOk || teamOk(c.team))
        : (!modelIds || modelIds.has(c.modelId)) && (!model || c.modelId === model)) &&
      (!needle || [c.entity, c.model, c.teamName, c.cause].some((t) => (t ?? '').toLowerCase().includes(needle)))
  );
}
