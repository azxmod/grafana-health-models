import { useEffect, useRef, useState } from 'react';

import type { Row } from '../Models/row';
import { FiringAlert, withActiveAlerts } from '../HealthModels/firing';
import { byDatasource, type DatasourceAlerts, listReady, noticeLine, readAlerts } from './readAlerts';

/**
 * The alerts firing now of the listed models, in one query per datasource (the alerts query with activeOnly and the
 * models that have some), only when `enabled` (the list has settled), and again when the page refreshes. A datasource's
 * answer is kept until the next refresh, so a filter that changes the list reads only the datasources it adds to; each
 * answer shows as it comes. `ready` is whether the list is for the models as they are now and can be shown (it has rows, or every datasource answered), `notice` what the answers
 * said (one line: Azure throttled and the list is older, or why it couldn't be read).
 */
export function useFiringAlerts(
  rows: Row[],
  reload: number,
  enabled: boolean
): { alerts: FiringAlert[]; ready: boolean; at: number; notice: string } {
  const [state, setState] = useState<{
    key?: string;
    alerts: FiringAlert[];
    at: number;
    notice: string;
    complete: boolean;
  }>({
    alerts: [],
    at: 0,
    notice: '',
    complete: false,
  });
  const cache = useRef({ reload, byAsk: new Map<string, DatasourceAlerts>() });
  const targets = withActiveAlerts(rows);
  const key = targets.map((r) => `${r.dsUid}|${r.status.id}|${r.status.activeAlerts}`).join('\n');
  useEffect(() => {
    if (!enabled) {
      return;
    }
    if (cache.current.reload !== reload) {
      cache.current = { reload, byAsk: new Map() };
    }
    const { byAsk } = cache.current;
    let live = true;
    const asks = [...byDatasource(targets)].map(([dsUid, rs]) => ({
      dsUid,
      rs,
      id: `${dsUid}|${rs.map((r) => `${r.status.id}|${r.status.activeAlerts}`).join(',')}`,
    }));
    const show = () => {
      const answered = asks.map((a) => byAsk.get(a.id)).filter((a): a is DatasourceAlerts => !!a);
      if (live && (answered.length > 0 || asks.length === 0)) {
        const alerts = answered.flatMap((a) => a.alerts);
        setState({
          key,
          alerts,
          at: Date.now(),
          notice: noticeLine(answered),
          complete: listReady(alerts.length, answered.length, asks.length),
        });
      }
    };
    show();
    asks
      .filter((a) => !byAsk.has(a.id))
      .forEach(async (a) => {
        byAsk.set(a.id, await readAlerts(a.dsUid, a.rs, { from: 'now-1h', to: 'now' }, true));
        show();
      });
    return () => {
      live = false;
    };
    // targets is what key says
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, reload, enabled]);
  return {
    alerts: state.alerts,
    ready: enabled && state.key === key && state.complete,
    at: state.at,
    notice: state.notice,
  };
}
