import { useMemo } from 'react';

import { appDatasources } from '../datasourceRoute';
import { useModelFilters } from './HealthModels/ModelFilters';
import { useDashboardLink, useModelRows, useRefresh } from './Models/useModelRows';

/**
 * What the model list pages (Commitments, Models, Alerts, Open cards, Maintenance) read the same way: the datasources,
 * the page's refresh, the model rows, the viewer's teams and the Team and Tenant filters, the Dashboard button's link.
 * `filtersReady` is whether the filters have what they need (the viewer's teams and stored choice), `settled` whether the
 * list can be shown: until then a page shows placeholder rows, not a wrong cut. `readOnRefresh: false` reads the models
 * once (a page whose own list is the one that refreshes).
 */
export function useListPage({ readOnRefresh = true }: { readOnRefresh?: boolean } = {}) {
  const datasources = useMemo(() => appDatasources(), []);
  const refresh = useRefresh();
  const model = useModelRows(datasources, readOnRefresh ? refresh.reload : 0, 0);
  const { rows, teamRows, teamsRead, mine, tenants, loaded } = model;
  const dashboard = useDashboardLink(rows);
  const myIds = useMemo(() => mine ?? [], [mine]);
  const f = useModelFilters(myIds, teamRows, tenants.multiple ? tenants.keys : []);
  const filtersReady = f.ready && teamsRead && mine !== undefined;
  return { datasources, refresh, ...model, dashboard, myIds, f, filtersReady, settled: loaded && filtersReady };
}
