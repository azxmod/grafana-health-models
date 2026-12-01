import React, { useMemo, useState } from 'react';
import { Combobox, ComboboxOption, Field, FilterInput, Stack } from '@grafana/ui';

import { HomeBox } from '../../components/HomeBox';
import { FilterRow } from '../../components/ListStates';
import { useUrlParams } from '../../components/useUrlParams';
import { ViewSwitch } from '../../components/ViewSwitch';
import { alertSortBy, AlertList, HistoryAlert } from '../Alerts/AlertList';
import { sortRows } from '../../components/listTable';
import { useLocalSort } from '../../components/useSort';
import { HandleDrawer } from '../Alerts/HandleDrawer';
import {
  entityOptions as entityChoices,
  narrowAlerts,
  severityOptions,
  statusOfAlert,
  useHandles,
  useModelAlerts,
} from '../Alerts/alertsData';
import { alertKey, handleCardOf } from '../Alerts/handleResource';
import { searchText } from '../HealthModels/filter';
import { type FiringAlert, sortAlerts } from '../HealthModels/firing';
import {
  ALERTS_ENTITY_PARAM,
  ALERTS_SEARCH_PARAM,
  ALERTS_SEVERITY_PARAM,
  ALERTS_VIEW_PARAM,
  overviewUrl,
} from './models';
import { ClearFilters, FiltersButton, SEARCH_WIDTH } from '../HealthModels/ModelFilters';
import type { Row } from './row';

interface Props {
  id: string;
  dsUid: string;
  name: string;
  row?: Row;
  /** Counts the page's refreshes: each reads the alerts again. */
  reload?: number;
}

/**
 * The Alerts tab of a model's page: the Alerts page's list (AlertList, without the Model column) for this model, the
 * views Firing and History (the last 24 hours) and the page's filter row: Search (`alertQ`, by entity name), Filters
 * with Severity and Entity, Clear. The view and the filters are in the URL (`alertView`, `alertEntity`,
 * `alertSeverity`, `alertQ`), so a link can open the tab on an entity. A click
 * on a row opens the alert's drawer (HandleDrawer) over the model's page; closing it leaves the model's page open.
 */
export function ModelAlertsTab({ id, dsUid, name, row, reload }: Props) {
  const { params, set: setParam, clear } = useUrlParams();
  const history = params.get(ALERTS_VIEW_PARAM) === 'history';
  const entity = params.get(ALERTS_ENTITY_PARAM) ?? undefined;
  const severity = params.get(ALERTS_SEVERITY_PARAM) ?? undefined;
  const q = params.get(ALERTS_SEARCH_PARAM) ?? undefined;
  const view = history ? 'history' : 'firing';
  const sorting = useLocalSort();
  const { alerts: all, ready, at } = useModelAlerts({ dsUid, id, name }, history, reload);
  const shown = useMemo(() => {
    const kept = narrowAlerts(all, { severity, entity, text: searchText(q) });
    return history ? kept.sort((a, b) => b.fired - a.fired) : (sortAlerts(kept) as HistoryAlert[]);
  }, [all, history, severity, entity, q]);
  const entityOptions = useMemo(() => entityChoices(all, entity), [all, entity]);

  // The alert's drawer, over this one: its row and its card (the open cards are read when an alert is handled)
  const [open, setOpen] = useState<string>();
  const { handles, changed } = useHandles();
  const alert = open ? all.find((a) => alertKey(a) === open) : undefined;

  const filterCount = (severity ? 1 : 0) + (entity ? 1 : 0);
  const header = (
    <>
      <ViewSwitch
        label="View"
        options={[
          { value: 'firing', label: 'Firing' },
          { value: 'history', label: 'History' },
        ]}
        value={view}
        onChange={(v) => setParam(ALERTS_VIEW_PARAM, v === 'history' ? 'history' : undefined)}
      />
      <FilterInput
        width={SEARCH_WIDTH}
        value={q ?? ''}
        placeholder="Search alerts"
        aria-label="Search"
        escapeRegex={false}
        onChange={(v) => setParam(ALERTS_SEARCH_PARAM, v || undefined)}
      />
      <FilterRow>
        <Stack gap={1.5} wrap="wrap" alignItems="center">
          <FiltersButton count={filterCount}>
            <Field label="Severity" noMargin>
              <Combobox
                width={28}
                options={severityOptions}
                value={severity ?? ''}
                aria-label="Severity"
                isClearable={!!severity}
                onChange={(o: ComboboxOption<string> | null) => setParam(ALERTS_SEVERITY_PARAM, o?.value || undefined)}
              />
            </Field>
            <Field label="Entity" noMargin>
              <Combobox
                width={28}
                options={entityOptions}
                value={entity ?? ''}
                aria-label="Entity"
                isClearable={!!entity}
                onChange={(o: ComboboxOption<string> | null) => setParam(ALERTS_ENTITY_PARAM, o?.value || undefined)}
              />
            </Field>
          </FiltersButton>
          <ClearFilters
            disabled={!filterCount && !q}
            onClick={() => clear([ALERTS_SEVERITY_PARAM, ALERTS_ENTITY_PARAM, ALERTS_SEARCH_PARAM])}
          />
        </Stack>
      </FilterRow>
    </>
  );
  const statusOf = (a: FiringAlert | HistoryAlert) => statusOfAlert(handles, a);
  return (
    <>
      <HomeBox testId="model-alerts-box" header={header}>
        <AlertList
          alerts={sortRows(shown, sorting.sort, alertSortBy(view, statusOf))}
          sorting={sorting}
          mode={view}
          now={at}
          onOpen={(a) => setOpen(alertKey(a))}
          href={() => '#'}
          statusOf={statusOf}
          ready={ready}
          withoutModel
          empty={
            all.length
              ? 'No alert matches'
              : history
                ? 'No alert was raised in the last 24 hours'
                : 'No alert is firing'
          }
        />
      </HomeBox>
      {alert && (
        <HandleDrawer
          key={open}
          card={history ? undefined : handleCardOf(handles, alert.modelId, alert.entityName)}
          alert={alert}
          readOnly={history}
          option="mute"
          typeOf={() => row?.status.type}
          dashboardHref={() => overviewUrl(dsUid, id)}
          onClose={() => setOpen(undefined)}
          onChanged={changed}
        />
      )}
    </>
  );
}
