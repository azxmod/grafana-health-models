import { useEffect, useMemo, useState } from 'react';

import { matchesSearch } from '../HealthModels/filter';
import { type FiringAlert, onlySeverity, SEVERITIES } from '../HealthModels/firing';
import type { HistoryAlert } from './AlertList';
import { alertStatus } from './AlertStatusBadge';
import { type HandleItem, handleItemOf, listHandles } from './handleResource';
import { readModelAlerts } from './readAlerts';

/*
 * What the Alerts page and a model page's Alerts tab share: the alerts of one model read and decoded (`useModelAlerts`,
 * over readAlerts.ts and decodeAlerts.ts), the open cards (`useHandles`), the status of a row, the filters' options and
 * what the filters keep.
 */

/** The options of the Severity filter. */
export const severityOptions = [{ value: '', label: 'All' }, ...SEVERITIES.map((v) => ({ value: v, label: v }))];

/** The options of the Entity filter: the entities of the alerts, by name; the chosen one stays offered when it has none. */
export function entityOptions(alerts: FiringAlert[], entity?: string) {
  const names = new Map<string, string>(
    alerts.filter((a) => a.entityName).map((a) => [a.entityName, a.entity || a.entityName])
  );
  if (entity && !names.has(entity)) {
    names.set(entity, entity);
  }
  return [{ value: '', label: 'All' }, ...[...names].map(([value, label]) => ({ value, label }))];
}

/** The alerts the filters keep: the severity, the entity and the search text (by entity, and by model name with `byModel`). */
export function narrowAlerts<T extends FiringAlert>(
  alerts: T[],
  f: { severity?: string; entity?: string; text: string; byModel?: boolean }
): T[] {
  return onlySeverity(alerts, f.severity).filter(
    (a) =>
      (!f.entity || a.entityName === f.entity) &&
      (f.byModel
        ? matchesSearch(f.text, a.modelName, a.entity, a.entityName)
        : matchesSearch(f.text, a.entity, a.entityName))
  ) as T[];
}

/**
 * The status of a row: how the incident ended (the history's `ending`), resolved in the history, else muted or
 * acknowledged by its open card, else firing. `ended`: an incident found by its number says itself that it ended.
 */
export function statusOfAlert(handles: HandleItem[], a: FiringAlert | HistoryAlert, ended = false) {
  const h = handleItemOf(handles, a.modelId, a.entityName);
  return alertStatus({
    resolved: ended || ('resolved' in a && a.resolved > 0),
    ending: 'ending' in a ? a.ending : undefined,
    ended: h?.ended,
    muted: h?.muted,
    acknowledged: h?.acknowledged,
  });
}

/** The alerts with an open card; `changed` reads them again (after an alert is handled). */
export function useHandles(reload?: number) {
  const [handles, setHandles] = useState<HandleItem[]>([]);
  const [handled, setHandled] = useState(0);
  useEffect(() => {
    listHandles().then(setHandles, () => setHandles([]));
  }, [reload, handled]);
  return { handles, changed: () => setHandled((n) => n + 1) };
}

/**
 * The alerts of one model: firing now (the last hour's table with activeOnly) or its history (the last 24 hours), read
 * again when `reload` changes. A failed read is no alerts. `ready` is whether the list is for the view asked.
 */
export function useModelAlerts(model: { dsUid: string; id: string; name: string }, history: boolean, reload?: number) {
  const { dsUid, id, name } = model;
  const view = history ? 'history' : 'firing';
  const [read, setRead] = useState<{ view: string; alerts: HistoryAlert[]; at: number }>();
  useEffect(() => {
    let live = true;
    const at = Date.now();
    readModelAlerts(
      dsUid,
      new Map([[id, { dsUid, name }]]),
      history ? { from: 'now-24h', to: 'now' } : { from: 'now-1h', to: 'now' },
      !history
    ).then((r) => live && setRead({ view, alerts: r.alerts, at }));
    return () => {
      live = false;
    };
  }, [dsUid, id, name, history, view, reload]);
  const ready = read?.view === view;
  const alerts = useMemo(() => (ready ? read!.alerts : []), [ready, read]);
  return { alerts, ready, at: read?.at ?? 0 };
}
