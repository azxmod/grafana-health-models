import { useEffect, useState } from 'react';
import { DataFrame, DataQuery, PanelData } from '@grafana/data';
import { getDataSourceSrv } from '@grafana/runtime';
import { from, lastValueFrom } from 'rxjs';

export type ExpandMode = 'all' | 'failing' | '';

/**
 * The panel option Nested models as the graph query takes it: `all`, `failing` (the failing path) or none, for Off, empty or anything else. A dashboard variable such as `${nested}` may give the text.
 */
export function expandModeOf(option: unknown, replaceVariables: (s: string) => string): ExpandMode {
  const text = typeof option === 'string' ? replaceVariables(option) : '';
  switch (text.trim().toLowerCase()) {
    case 'all':
      return 'all';
    case 'failing':
    case 'failing path':
      return 'failing';
    default:
      return '';
  }
}

/**
 * The graph with the nested models opened (the graph query's expandNested, below the focused entity), for the panel
 * option "Nested models": the panel's own query again, so a dashboard keeps the plain query (the Health model
 * dashboard puts the mode in its query instead). Undefined while it is off or being read. The card images don't use
 * it: their dashboard variable `expand` makes the dashboard's own query expanded.
 */
export function useExpanded(mode: ExpandMode, data: PanelData, focus: string, depth?: string): DataFrame[] | undefined {
  const enabled = mode !== '';
  const request = data.request;
  const target = request?.targets[0] as { datasource?: { uid?: string } } | undefined;
  const key = `${request?.requestId}|${mode}|${focus}|${depth ?? ''}`;
  const [state, setState] = useState<{ key: string; series: DataFrame[] }>();
  useEffect(() => {
    if (!enabled || !request || !target?.datasource) {
      return;
    }
    let cancelled = false;
    getDataSourceSrv()
      .get(target.datasource)
      .then((ds) =>
        lastValueFrom(
          from(
            ds.query({
              ...request,
              targets: [{ ...request.targets[0], expandNested: mode, entity: focus, nestingDepth: depth } as DataQuery],
            })
          )
        )
      )
      .then((res) => !cancelled && setState({ key, series: res.data as DataFrame[] }))
      .catch(() => !cancelled && setState(undefined));
    return () => {
      cancelled = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [enabled, key]);
  return enabled && state?.key === key ? state.series : undefined;
}
