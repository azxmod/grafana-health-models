import React, { useEffect, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { Alert, Combobox, ComboboxOption, EmptyState, Stack, Text } from '@grafana/ui';

import { errorMessage } from '../../backend';
import { AppFrame } from '../../components/AppFrame';
import { HomeBox, PlaceholderRows } from '../../components/HomeBox';
import { DIAG_AREAS, DiagReply, filterDiagnostics, readDiagnostics } from '../../diagnostics';
import { FilterRow } from '../../components/ListStates';
import { useUrlParams } from '../../components/useUrlParams';
import { ViewSwitch } from '../../components/ViewSwitch';
import { ClearFilters } from '../HealthModels/ModelFilters';
import { DIAG_SORT, DIAG_SORT_KEYS, DiagnosticsList } from './DiagnosticsList';
import { sortRows } from '../../components/listTable';
import { useSort } from '../../components/useSort';
import { RenderLogTab } from './RenderLogTab';

/**
 * The Diagnostics page, /a/<app>/diagnostics: what AzX Health Models sees is wrong or odd, as lines of facts (what, where, since
 * when, how often) in three areas, Plugin, Models and Entities. One box (HomeBox): the view switch All | Plugin | Models | Entities
 * at the left (`?area=`, All has none; a viewer who can't read the Plugin lines has no Plugin option), the filter Model
 * with Clear filters at the right (`?model=`; the model page's Diagnostics box
 * links here with `?model=`), then the list (DiagnosticsList). The backend computes the lines on each read (resource
 * diagnostics), read when the page opens. Everyone reads; the Plugin lines are for Editors and Admins.
 */
export function DiagnosticsPage() {
  const [params] = useSearchParams();
  const tab = params.get('tab');
  return tab === 'rendering' ? <RenderLogTab /> : <DiagnosticsTab />;
}

function DiagnosticsTab() {
  const { params, set: setParam, clear } = useUrlParams();
  const [reply, setReply] = useState<DiagReply>();
  const [error, setError] = useState<string>();
  const areaParam = DIAG_AREAS.find((a) => a.value === params.get('area'))?.value ?? '';
  const model = params.get('model') ?? '';
  useEffect(() => {
    readDiagnostics().then(
      (r) => {
        setReply(r);
        setError(undefined);
      },
      (e) => setError(errorMessage(e))
    );
  }, []);
  const models = Array.from(
    new Map((reply?.lines ?? []).filter((l) => l.model).map((l) => [l.model!, l.modelName || l.model!])).entries()
  ).map(([value, label]) => ({ value, label }));
  // Plugin lines are for Editors and Admins: a viewer's switch has no Plugin, and its address falls back to All
  const areaOptions = [
    { value: '', label: 'All' },
    ...DIAG_AREAS.filter((a) => a.value !== 'plugin' || !reply?.restricted),
  ];
  const area = areaOptions.some((a) => a.value === areaParam) ? areaParam : '';
  const sorting = useSort(DIAG_SORT_KEYS);
  const lines = sortRows(filterDiagnostics(reply?.lines ?? [], area, model), sorting.sort, DIAG_SORT);

  const header = (
    <>
      <ViewSwitch label="Area" options={areaOptions} value={area} onChange={(v) => setParam('area', v)} />
      <FilterRow>
        <Stack gap={1.5} alignItems="center" wrap="nowrap">
          <Stack gap={1} alignItems="center" wrap="nowrap">
            <Text variant="bodySmall" color="secondary">
              Model
            </Text>
            <Combobox
              width={26}
              options={models}
              value={model || null}
              placeholder="All"
              aria-label="Model"
              isClearable
              onChange={(o: ComboboxOption<string> | null) => setParam('model', o?.value)}
            />
          </Stack>
          <ClearFilters disabled={!area && !model} onClick={() => clear(['area', 'model'])} />
        </Stack>
      </FilterRow>
    </>
  );

  return (
    <AppFrame page="diagnostics" diagnosticsTab="diagnostics">
      <HomeBox testId="diagnostics-box" header={header}>
        {error && (
          <Alert severity="error" title="Can't read the diagnostics">
            {error}
          </Alert>
        )}
        {!reply && !error && <PlaceholderRows />}
        {reply && (
          <>
            {reply.problems.map((p) => (
              <Alert key={p} severity="warning" title="">
                {p}
              </Alert>
            ))}
            {reply.restricted && (
              <Alert severity="info" title="">
                The Plugin lines are for Editors and Admins.
              </Alert>
            )}
            {lines.length ? (
              <DiagnosticsList lines={lines} sorting={sorting} />
            ) : (
              <EmptyState variant="completed" message="Nothing to report">
                {area || model ? 'No line matches the filters.' : 'AzX Health Models sees nothing wrong.'}
              </EmptyState>
            )}
          </>
        )}
      </HomeBox>
    </AppFrame>
  );
}
