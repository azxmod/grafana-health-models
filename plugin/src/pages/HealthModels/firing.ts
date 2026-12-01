import { type DataFrame, dateTimeFormat } from '@grafana/data';

import { decodeAlerts } from '../Alerts/decodeAlerts';
import { entityUrl, overviewUrl } from '../Models/models';
import type { Row } from '../Models/row';

// The Alerts page's pure parts (tested) and its read: the alerts firing now of the listed models.

/** One alert firing now, with the model it belongs to. */
export interface FiringAlert {
  dsUid: string;
  modelId: string;
  modelName: string;
  /** The entity or commitment, as the model shows it, and its name for links. */
  entity: string;
  entityName: string;
  severity: string;
  /** When it fired (ms); 0 when unknown. */
  fired: number;
  /** The incident's running number; none (0 or missing) for an alert the plugin never posted. */
  incident?: number;
}

/** The alerts query's frame with activeOnly (Fired, Entity, entityName, Severity columns) as alerts of the model. */
export function firingFrom(frames: DataFrame[], model: { dsUid: string; id: string; name: string }): FiringAlert[] {
  // The decoder also reads Resolved and Ending; a firing alert has neither, so they are dropped on purpose
  return decodeAlerts(frames, () => model).map(({ resolved: _resolved, ending: _ending, ...alert }) => alert);
}

/** The severities the Severity filter offers. */
export const SEVERITIES = ['Sev0', 'Sev1', 'Sev2', 'Sev3', 'Sev4'];

/** The alerts of one severity (case ignored); none given: all of them. */
export const onlySeverity = (alerts: FiringAlert[], severity?: string): FiringAlert[] =>
  severity ? alerts.filter((a) => a.severity.toLowerCase() === severity.toLowerCase()) : alerts;

/**
 * The alerts in the box's order: the most severe first, then the one that has fired longest (alerts without a time
 * last), then by entity.
 */
export function sortAlerts(alerts: FiringAlert[]): FiringAlert[] {
  const rank = (a: FiringAlert) => Number(/^sev(\d)$/i.exec(a.severity)?.[1] ?? 9);
  const age = (a: FiringAlert) => a.fired || Number.MAX_SAFE_INTEGER;
  return [...alerts].sort(
    (a, b) => rank(a) - rank(b) || Math.sign(age(a) - age(b)) || a.entity.localeCompare(b.entity)
  );
}

/** When it fired for the list: "Today 15:46", "Yesterday 09:12", else "18 Nov 09:12"; "" when unknown. */
export function formatFired(fired: number, now: number, timeZone: string): string {
  if (!fired) {
    return '';
  }
  const day = (t: number) => dateTimeFormat(t, { timeZone, format: 'YYYY-MM-DD' });
  const time = dateTimeFormat(fired, { timeZone, format: 'HH:mm' });
  if (day(fired) === day(now)) {
    return `Today ${time}`;
  }
  if (day(fired) === day(now - 86_400_000)) {
    return `Yesterday ${time}`;
  }
  return dateTimeFormat(fired, { timeZone, format: 'D MMM HH:mm' });
}

/** How long an alert has fired, in the largest two units: "3 min", "2 h 5 min", "1 d 4 h"; "" when it is unknown. */
export function firingFor(fired: number, now: number): string {
  if (!fired || now < fired) {
    return '';
  }
  const min = Math.floor((now - fired) / 60_000);
  if (min < 1) {
    return 'under a minute';
  }
  if (min < 60) {
    return `${min} min`;
  }
  const h = Math.floor(min / 60);
  if (h < 24) {
    return min % 60 ? `${h} h ${min % 60} min` : `${h} h`;
  }
  return h % 24 ? `${Math.floor(h / 24)} d ${h % 24} h` : `${Math.floor(h / 24)} d`;
}

/** Where a firing alert opens: its entity on the Health model dashboard, or the model's dashboard for the model's own alert. */
export function firingUrl(a: FiringAlert): string {
  if (!a.entityName || a.entityName === a.modelName) {
    return overviewUrl(a.dsUid, a.modelId);
  }
  return entityUrl(a.dsUid, a.modelId, a.entityName);
}

/**
 * Whether the alerts query lists what the row counts: not for an Azure model set to Grafana alerts, whose row counts its
 * unhealthy entities while the query reads Azure's own alerts.
 */
export const listsItsAlerts = (r: Pick<Row, 'status'>): boolean =>
  !(r.status.alertsChoice && r.status.alertsSource === 'grafana');

/** The models whose alerts are read: those with some active, as the status counted them, that the query lists. */
export const withActiveAlerts = (rows: Row[]): Row[] =>
  rows.filter((r) => r.status.id && (r.status.activeAlerts ?? 0) > 0 && listsItsAlerts(r));

/** How many models have active alerts the box doesn't list (see listsItsAlerts). */
export const unlistedModels = (rows: Row[]): number =>
  rows.filter((r) => r.status.id && (r.status.activeAlerts ?? 0) > 0 && !listsItsAlerts(r)).length;

/** fn over the items, at most `limit` at a time; the results in the items' order. */
export async function mapLimited<T, R>(items: T[], limit: number, fn: (item: T) => Promise<R>): Promise<R[]> {
  const out: R[] = new Array(items.length);
  let next = 0;
  const worker = async () => {
    while (next < items.length) {
      const i = next++;
      out[i] = await fn(items[i]);
    }
  };
  await Promise.all(Array.from({ length: Math.min(limit, items.length) }, worker));
  return out;
}
