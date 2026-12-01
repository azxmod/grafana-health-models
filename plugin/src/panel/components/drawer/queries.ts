import { useEffect, useState } from 'react';
import { lastValueFrom } from 'rxjs';
import { DataFrame, PanelData, TimeRange } from '@grafana/data';
import { BackendDataSourceResponse, getBackendSrv, toDataQueryResponse } from '@grafana/runtime';

/** A table's rows. */
export const rows = (d: PanelData) => d.series[0]?.length ?? 0;

/** Some of the entity view's queries (plugin/dashboards/main.go), as [refId, queryType], in one request. */
export function useFrames(
  datasource: string,
  modelId: string,
  entity: string,
  timeRange: TimeRange,
  /** Runs the queries again when it changes (Refresh). */
  run: number,
  queries: Array<[string, string]>,
  /** More fields of every query (the daily status's entities and time zone). */
  extra?: Record<string, unknown>
) {
  const from = timeRange.from.valueOf();
  const to = timeRange.to.valueOf();
  // The result belongs to its request: another entity or time range shows loading until its own arrives
  const key = JSON.stringify([datasource, modelId, entity, from, to, run, queries, extra]);
  const [state, setState] = useState<{ key?: string; data?: DataFrame[]; error?: string }>({});
  useEffect(() => {
    if (queries.length === 0) {
      return;
    }
    let canceled = false;
    const query = (refId: string, queryType: string) => ({
      refId,
      queryType,
      modelId,
      entity,
      datasource: { uid: datasource },
      ...extra,
    });
    lastValueFrom(
      getBackendSrv().fetch<BackendDataSourceResponse>({
        url: '/api/ds/query',
        method: 'POST',
        data: {
          queries: queries.map(([refId, queryType]) => query(refId, queryType)),
          from: String(from),
          to: String(to),
        },
        showErrorAlert: false,
      })
    )
      .then((res) => {
        const r = toDataQueryResponse(res);
        if (!canceled) {
          const error = r.errors?.[0]?.message;
          setState(error ? { key, error } : { key, data: r.data });
        }
      })
      .catch((e) => {
        if (!canceled) {
          const r = toDataQueryResponse(e);
          setState({ key, error: r.errors?.[0]?.message ?? e?.data?.message ?? String(e) });
        }
      });
    return () => {
      canceled = true;
    };
    // key covers the queries' contents (a new array every render)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key]);
  return state.key === key ? state : {};
}

/**
 * The width of the drawer's content, for the visualizations (they need pixel sizes). A callback ref: the drawer
 * mounts its content after the first render.
 */
export function useWidth(): [(el: HTMLDivElement | null) => void, number] {
  const [el, setEl] = useState<HTMLDivElement | null>(null);
  const [width, setWidth] = useState(0);
  useEffect(() => {
    if (!el) {
      return;
    }
    const observer = new ResizeObserver(([e]) => setWidth(Math.floor(e.contentRect.width)));
    observer.observe(el);
    return () => observer.disconnect();
  }, [el]);
  return [setEl, width];
}
