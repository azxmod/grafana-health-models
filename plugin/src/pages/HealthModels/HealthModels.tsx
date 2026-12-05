import React, { useEffect, useMemo, useState } from 'react';
import { Alert, EmptyState, Stack } from '@grafana/ui';

import { AppFrame } from '../../components/AppFrame';
import { openModelPage } from '../../routes';
import { getStateStatus, stateTitle, StateStatus } from '../../settings';
import { FilterRow, ListError, NoDatasource } from '../../components/ListStates';
import { useListPage } from '../useListPage';
import { BoxHint, HomeBox } from '../../components/HomeBox';
import { ModelList, ModelRow } from './ModelRow';
import { filterRows, hasCommitments } from './filter';
import { ModelFilters, SearchBox } from './ModelFilters';
import { MODEL_SORT, MODEL_SORT_KEYS, sortTiles } from './tiles';
import { sortRows } from '../../components/listTable';
import { useSort } from '../../components/useSort';
import { readNote, useNow } from '../../panel/readAt';
import { useStrips, useVisibleTiles } from './useTileData';

/**
 * The root page, Commitments, in boxed sections as on Grafana's home page (HomeBox), there at once and each filling in
 * on its own. The Models box: a list
 * of rows (ModelRow) worst state first, with the state, the 24 h strip (useTileData: entityHistory per model, for the
 * rows on screen, four at a time, no sooner than every 5 min), active alerts, owner; a click opens its dashboard. The models are read per source (useModels) and shown at once when every source has answered: placeholder rows
 * and placeholder rows until then, and a refresh keeps the list until its own is read.
 * The empty messages show only once everything is read. Pure parts (order, segments, text): tiles.ts. Filters
 * (ModelFilters, shared with the Models page, on the box's top row): Team (My teams: the models the viewer's
 * teams own, act on or follow; All; No owner; one team; remembered per viewer, All for Grafana Admins and people in no team at
 * first), Tenant, Type and State. The favorites are on the Models page. The header row says when the states were read ("Last update 1 min ago"). A click on a row opens the model's page (ModelPage).
 */

export function HealthModelsPage() {
  const { datasources, refresh, rows, error, loading, teamRows, tenants, dashboard, myIds, f, filtersReady, settled } =
    useListPage();
  const [stateStatus, setStateStatus] = useState<StateStatus>();
  useEffect(() => {
    getStateStatus().then(setStateStatus);
  }, []);

  // Every model the filters keep, worst first, and the ones with a commitment of them
  const sorting = useSort(MODEL_SORT_KEYS);
  const shown = useMemo(
    () => sortRows(sortTiles(filterRows(rows, f.filters, myIds)), sorting.sort, MODEL_SORT),
    [rows, f.filters, myIds, sorting.sort]
  );
  const listed = useMemo(() => shown.filter(hasCommitments), [shown]);
  const { visible, observe } = useVisibleTiles();
  const strips = useStrips(listed, refresh.reload, visible);

  // The states of a source with a poll are as old as its last read: the oldest of the listed models says how old
  const reads = listed.map((r) => r.status.readAt).filter((t): t is number => !!t && t > 0);
  const note = readNote(reads.length ? Math.min(...reads) : undefined, useNow(reads.length > 0, 10_000))?.text;

  const header = (
    <>
      <Stack gap={2} alignItems="center" wrap="wrap">
        {note && <BoxHint>{note.replace(/^States as of /, 'Last update ')}</BoxHint>}
      </Stack>
      <SearchBox f={f} placeholder="Search models" />
      <FilterRow>
        <ModelFilters rows={rows} myIds={myIds} teams={teamRows} tenants={tenants.options} withState f={f} />
      </FilterRow>
    </>
  );

  return (
    <AppFrame page="overview" refresh={{ state: refresh, loading }} dashboard={dashboard}>
      {stateStatus?.problem && !stateStatus.noDatabase && (
        <Alert severity="warning" title={stateTitle(stateStatus)}>
          {stateStatus.problem}
        </Alert>
      )}
      {!datasources.length ? (
        <NoDatasource />
      ) : (
        <Stack direction="column" gap={2}>
          <HomeBox testId="models-box" header={header}>
            {error ? (
              <ListError error={error} padded />
            ) : (
              <>
                {listed.length > 0 && filtersReady ? (
                  <ModelList sorting={sorting}>
                    {listed.map((r) => (
                      <ModelRow
                        onOpen={openModelPage}
                        key={r.status.id || r.status.name}
                        row={r}
                        strip={strips[r.status.id]}
                        showTenant={tenants.multiple}
                        observe={observe}
                      />
                    ))}
                  </ModelList>
                ) : !settled ? (
                  <ModelList loading sorting={sorting} />
                ) : !rows.length ? (
                  <EmptyState variant="not-found" message="No health models">
                    No datasource&apos;s identity can see a health model.
                  </EmptyState>
                ) : !rows.some(hasCommitments) ? (
                  <EmptyState variant="not-found" message="No model has a commitment">
                    A commitment is an entity with a health objective. Add one to a model to see it here.
                  </EmptyState>
                ) : (
                  <EmptyState variant="not-found" message="No health models match">
                    Change the filters, or pick All under Team.
                  </EmptyState>
                )}
              </>
            )}
          </HomeBox>
        </Stack>
      )}
    </AppFrame>
  );
}
