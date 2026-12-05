import React, { useCallback, useMemo, useState } from 'react';
import { EmptyState } from '@grafana/ui';

import { NoDatasource } from '../../components/ListStates';
import { usePaging } from '../../components/paging';
import { useDrawerParam } from '../../components/useDrawerParam';
import { useModelRows, useRefresh } from '../Models/useModelRows';
import { TeamDrawer } from './TeamDrawer';
import { TEAM_SORT_KEYS, TeamList, teamSortBy, TeamPlaceholders } from './TeamRows';
import { sortRows } from '../../components/listTable';
import { useSort } from '../../components/useSort';
import { appDatasources } from '../../datasourceRoute';

/**
 * The Teams tab of the Settings page (the default tab): a row per Grafana team in the model rows' look (TeamRows): its
 * channel, what it owns, its subscriptions and last change. A row's cog opens the team's settings drawer (TeamDrawer)
 * over the list, which stays mounted: the URL's `?team=<Grafana team ID>` carries it (useDrawerParam), ; a change in it is asked about first when unsaved, and a save reads the owners
 * again. The tab fills the list panel of the page's box.
 */
export function TeamsTab() {
  const datasources = useMemo(() => appDatasources(), []);
  const refresh = useRefresh();
  // Counts the saves in the drawer: the rows read the operations again
  const [ownersRead, setOwnersRead] = useState(0);
  const team = useDrawerParam('team', 'teamDrawer', 'team', []);
  const { rows, settings, teamRows, teamsRead } = useModelRows(datasources, refresh.reload, ownersRead);
  const sorting = useSort(TEAM_SORT_KEYS);
  const sortedTeams = useMemo(
    () => sortRows(teamRows, sorting.sort, teamSortBy(settings.models ?? {})),
    [teamRows, sorting.sort, settings.models]
  );
  const paging = usePaging(sortedTeams, teamsRead);
  const modelName = useCallback(
    (id: string) =>
      rows.find((r) => r.status.id.toLowerCase() === id.toLowerCase())?.status.name ?? id.split('/').pop() ?? id,
    [rows]
  );
  return (
    <>
      {!datasources.length ? (
        <NoDatasource />
      ) : !teamsRead ? (
        <TeamPlaceholders />
      ) : teamRows.length ? (
        <TeamList
          teams={paging.rows}
          models={settings.models ?? {}}
          modelName={modelName}
          onSettings={team.request}
          sorting={sorting}
        />
      ) : (
        <EmptyState variant="not-found" message="No teams">
          Grafana has no teams yet. An org Admin creates them under Administration, Users and access, Teams.
        </EmptyState>
      )}
      {paging.pager}
      {team.open && (
        <TeamDrawer
          key={team.open}
          id={team.open}
          onClose={() => team.request(undefined)}
          onChanged={() => setOwnersRead((n) => n + 1)}
          onDirty={team.setDirty}
        />
      )}
      {team.confirm}
    </>
  );
}
