import React, { useMemo, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { Button, EmptyState, Stack } from '@grafana/ui';

import { AppFrame } from '../../components/AppFrame';
import { openModelPage } from '../../routes';
import { FilterRow, ListError, NoDatasource } from '../../components/ListStates';
import { useListPage } from '../useListPage';
import { filterRows } from '../HealthModels/filter';
import { ViewSwitch } from '../../components/ViewSwitch';
import { HomeBox } from '../../components/HomeBox';
import { usePaging, withoutPage } from '../../components/paging';
import { ModelFilters, SearchBox } from '../HealthModels/ModelFilters';
import { ModelList, ModelRow } from '../HealthModels/ModelRow';
import { MODEL_SORT, MODEL_SORT_KEYS, sortTiles } from '../HealthModels/tiles';
import { sortRows } from '../../components/listTable';
import { useSort } from '../../components/useSort';
import { useStrips, useVisibleTiles } from '../HealthModels/useTileData';
import { viewOf, viewRows } from '../Models/scope';
import { canManageModels, RESCAN_MS } from '../Models/customModel/DefinitionSection';
import { ModelDefinitionDrawer } from '../Models/customModel/ModelDefinitionDrawer';
import { useSavedNote } from '../../components/SavedNote';

/**
 * The Models page, /a/<app>/models: one box (HomeBox) with the views All (the default) and Favorites (`?tab=favorites`: the starred models, each row with the Default toggle) and the filters (Team, Tenant, Type, State: ModelFilters, as the
 * root page's, with their stored values) on its top row, right-aligned, and the list of every model the filters keep,
 * worst state first, in the root page's rows (ModelRow, rowGrid). The models are read as the root page reads them: per
 * source (useModelRows), placeholder rows until every source has answered, the
 * strips and commitments (useTileData) for the rows on screen. A click on a row opens the model's page (ModelPage). The root page has the commitments, the favorites and the firing alerts; the Settings page lists the teams.
 */
export function AllModelsPage() {
  const { datasources, refresh, rows, error, loading, loaded, teamRows, tenants, dashboard, myIds, f, filtersReady } =
    useListPage();
  const [params, setParams] = useSearchParams();
  const view = viewOf(params.get('tab'));
  const favorites = view === 'favorites';
  // Favorites is a `?tab=` in the URL; All has none
  const setView = (v: typeof view) => {
    setParams((p) => {
      const next = withoutPage(p);
      if (v === 'favorites') {
        next.set('tab', 'favorites');
      } else {
        next.delete('tab');
      }
      return next;
    });
  };
  const [adding, setAdding] = useState(false);
  const note = useSavedNote();
  const sorting = useSort(MODEL_SORT_KEYS);
  const shown = useMemo(
    () => sortRows(sortTiles(filterRows(viewRows(rows, view), f.filters, myIds)), sorting.sort, MODEL_SORT),
    [rows, f.filters, myIds, view, sorting.sort]
  );
  const paging = usePaging(shown, loaded && filtersReady);
  const { visible, observe } = useVisibleTiles();
  const strips = useStrips(paging.rows, refresh.reload, visible);
  const settled = loaded && filtersReady;

  const header = (
    <>
      <ViewSwitch
        label="View"
        options={[
          { value: 'all', label: 'All' },
          { value: 'favorites', label: 'Favorites' },
        ]}
        value={view}
        onChange={setView}
      />
      {canManageModels() && (
        <Button variant="secondary" icon="plus" onClick={() => setAdding(true)} data-testid="add-model">
          Add model
        </Button>
      )}
      <SearchBox f={f} placeholder="Search models" />
      <FilterRow>
        <ModelFilters rows={rows} myIds={myIds} teams={teamRows} tenants={tenants.options} withState f={f} />
      </FilterRow>
    </>
  );

  return (
    <AppFrame page="models" refresh={{ state: refresh, loading }} dashboard={dashboard} actions={note.note}>
      {!datasources.length ? (
        <NoDatasource />
      ) : (
        <Stack direction="column" gap={2}>
          <HomeBox testId="all-models-box" header={header} footer={paging.pager}>
            <div data-testid="models-tab">
              {error ? (
                <ListError error={error} padded />
              ) : shown.length > 0 && filtersReady ? (
                <ModelList sorting={sorting}>
                  {paging.rows.map((r) => (
                    <ModelRow
                      key={r.status.id || r.status.name}
                      row={r}
                      strip={strips[r.status.id]}
                      showTenant={tenants.multiple}
                      withStar
                      withDefault={favorites}
                      onOpen={openModelPage}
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
              ) : favorites && !rows.some((r) => r.favorite) ? (
                <EmptyState variant="not-found" message="No favorites yet">
                  Select the star on a model&apos;s row to keep it here.
                </EmptyState>
              ) : (
                <EmptyState variant="not-found" message="No health models match">
                  Change the filters, or pick All under Team.
                </EmptyState>
              )}
            </div>
          </HomeBox>
        </Stack>
      )}
      {adding && (
        <ModelDefinitionDrawer
          start={{ kind: 'new' }}
          onClose={() => setAdding(false)}
          onSaved={() => {
            setAdding(false);
            note.show('Saved; it shows in the list within a few seconds');
            refresh.reloadNow();
            // The source rescans its models every 10 s: read the list again once it has
            window.setTimeout(refresh.reloadNow, RESCAN_MS);
          }}
        />
      )}
    </AppFrame>
  );
}
