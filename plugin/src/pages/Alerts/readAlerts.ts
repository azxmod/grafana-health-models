import type { DataFrame } from '@grafana/data';

import { errorMessage, queryDatasource } from '../../backend';
import { decodeAlerts } from './decodeAlerts';
import type { Row } from '../Models/row';
import type { HistoryAlert } from './AlertList';

// The Alerts page's reads: one alerts query per datasource for all of its models (the query's `modelIds`), never one
// per model, so the number of Azure requests doesn't grow with the number of models.

/** The alerts one datasource answered, and what it said about them (a warning of its own, or why it failed). */
export interface DatasourceAlerts {
  alerts: HistoryAlert[];
  notices: string[];
}

/** The models of the rows, by datasource. */
export function byDatasource(rows: Row[]): Map<string, Row[]> {
  const out = new Map<string, Row[]>();
  for (const r of rows.filter((x) => x.status.id)) {
    out.set(r.dsUid, [...(out.get(r.dsUid) ?? []), r]);
  }
  return out;
}

/**
 * The rows of the alerts query's table (Fired, Entity, entityName, Severity, Resolved, Ending, Incident and modelId
 * columns) as alerts of the models; a row of a model that isn't listed is left out.
 */
export function alertsFromTable(
  frames: DataFrame[],
  models: Map<string, { dsUid: string; name: string }>
): HistoryAlert[] {
  return decodeAlerts(frames, (id) => {
    const model = models.get(id);
    return model && { ...model, id };
  });
}

/** The warnings the answer's tables carry (Azure throttled and the list is an older read, models that couldn't be read). */
export function noticesOf(frames: DataFrame[]): string[] {
  return [...new Set(frames.flatMap((f) => (f.meta?.notices ?? []).map((n) => n.text)))];
}

/**
 * The alerts of the models of one datasource, in one query: those that fired in the range, or with `activeOnly` those
 * firing now. A failed read is no alerts and one notice with its reason.
 */
export async function readAlerts(
  dsUid: string,
  rows: Row[],
  range: { from: string; to: string },
  activeOnly = false
): Promise<DatasourceAlerts> {
  return readModelAlerts(
    dsUid,
    new Map(rows.map((r) => [r.status.id, { dsUid, name: r.status.name }])),
    range,
    activeOnly
  );
}

/** The same read for the models of one datasource named by id: the Alerts page's lists and a model page's Alerts tab. */
export async function readModelAlerts(
  dsUid: string,
  models: Map<string, { dsUid: string; name: string }>,
  range: { from: string; to: string },
  activeOnly = false
): Promise<DatasourceAlerts> {
  try {
    // One model is asked with `modelId`: its read falls back to the per-model one when the shared Azure read is busy
    const [only, ...more] = [...models];
    const ask = more.length || !only ? { modelIds: [...models.keys()] } : { modelId: only[0] };
    const frames = await queryDatasource(
      dsUid,
      { queryType: 'alerts', ...ask, ...(activeOnly ? { activeOnly } : {}) },
      range,
      false
    );
    // (that table has no modelId column: all its rows are the one model's)
    const alerts = ask.modelId
      ? decodeAlerts(frames, () => ({ dsUid, id: only[0], name: only[1].name }))
      : alertsFromTable(frames, models);
    return { alerts, notices: noticesOf(frames) };
  } catch (e) {
    return { alerts: [], notices: [`The alerts could not be read: ${errorMessage(e)}`] };
  }
}

/** The notices of the answers as the one line the page shows (the same text from two datasources is said once). */
export const noticeLine = (answers: Iterable<DatasourceAlerts>): string =>
  [...new Set([...answers].flatMap((a) => a.notices))].join(' ');

/**
 * Whether the list can be shown: it has rows (they show as the datasources answer), or every datasource has answered, so
 * that "No alerts" is never said while one is still being asked.
 */
export const listReady = (rows: number, answered: number, asked: number): boolean => rows > 0 || answered >= asked;
