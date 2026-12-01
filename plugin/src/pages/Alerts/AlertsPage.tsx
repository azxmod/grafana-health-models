import React, { useEffect, useMemo, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { TimeRange } from '@grafana/data';
import { Alert, Combobox, ComboboxOption, Field, Stack, TimeRangeInput } from '@grafana/ui';

import { AppFrame } from '../../components/AppFrame';
import { APP_PAGE_URLS, modelUrl, openModelPage } from '../../routes';
import { HomeBox } from '../../components/HomeBox';
import { FilterRow, ListError } from '../../components/ListStates';
import { useUrlParams } from '../../components/useUrlParams';
import { usePaging, withoutPage } from '../../components/paging';
import { filterRows, searchText } from '../HealthModels/filter';
import { type FiringAlert, sortAlerts } from '../HealthModels/firing';
import { ModelFilters, SearchBox } from '../HealthModels/ModelFilters';
import { sortTiles } from '../HealthModels/tiles';
import { overviewUrl } from '../Models/models';
import { useListPage } from '../useListPage';
import { ALERT_SORT_KEYS, alertSortBy, AlertList, HistoryAlert } from './AlertList';
import { sortRows } from '../../components/listTable';
import { useSort } from '../../components/useSort';
import { AlertViews, alertViewOf } from './AlertViews';
import { OpenCardsPage } from './OpenCardsPage';
import { byDatasource, type DatasourceAlerts, listReady, noticeLine, readAlerts } from './readAlerts';
import { parseRange, rangeParams } from './range';
import { HandleDrawer } from './HandleDrawer';
import { entityOptions as entityChoices, narrowAlerts, severityOptions, statusOfAlert, useHandles } from './alertsData';
import { alertKey, handleCardOf, optionOf } from './handleResource';
import { useFiringAlerts } from './useFiringAlerts';
import { useReloadOnView } from './useReloadOnView';
import { rowOfIncident, useIncidentParam } from './useIncidentParam';

/**
 * The Alerts page, /a/<app>/alerts: the alerts of the health models in three views, as page addresses: Firing (the default:
 * the alerts firing now of the models the filters keep, read per model that has some) and History (`?tab=history`: the
 * alerts the models raised in the time range of the toolbar's picker, firing or resolved, newest first) and Open cards (`?tab=open-cards`, OpenCardsPage: the cards still open in a channel). The filters on
 * the row above the list are the Search (text narrows by model and entity name; `#123` and Enter open the incident), the Team (the stored filter the other lists share), Severity and Model. A click on a row
 * opens the alert's drawer (HandleDrawer) here; its model button opens the model's page.
 */
export function AlertsPage() {
  const [params] = useSearchParams();
  return alertViewOf(params.get('tab')) === 'open-cards' ? <OpenCardsPage /> : <FiringAndHistory />;
}

function FiringAndHistory() {
  const { refresh, rows, error, loading, teamRows, tenants, dashboard, myIds, f, settled } = useListPage();
  const { params, setParams, set: setUrlParam } = useUrlParams(true);
  const history = params.get('tab') === 'history';
  useReloadOnView(history ? 'history' : 'firing', refresh.reloadNow);
  // The Model and Entity filters are `?model=` and `?entity=`, so a link can filter (the model page's Alerts button)
  const model = params.get('model') ?? undefined;
  const severity = params.get('severity') ?? undefined;
  const entity = params.get('entity') ?? undefined;
  // (a new Model filter leaves the Entity filter, whose entities were the old model's)
  const setParam = (key: string, value?: string) =>
    setUrlParam(key, value, { alsoClear: key === 'model' ? ['entity'] : [] });
  // The alerts with an open card, and the alert's drawer: `?alert=<model>|<entity>|<fired>` (a click on a row) or
  // `?handle=<card key>&option=mute|resolve` (the card's links)
  const { handles, changed: handleChanged } = useHandles(refresh.reload);
  const handle = params.get('handle') ?? undefined;
  const alertParam = params.get('alert') ?? undefined;
  const openAlert = (a?: { modelId: string; entityName: string; fired: number }) =>
    setParams(
      (p) => {
        const next = new URLSearchParams(p);
        ['handle', 'option', 'alert', 'section', 'fired'].forEach((k) => next.delete(k));
        if (a) {
          next.set('alert', alertKey(a));
        }
        return next;
      },
      { replace: !a || !!alertParam || !!handle }
    );
  // `?incident=<number>`: the incident the number names as an alert for the drawer
  const incident = useIncidentParam(rows);
  // The time range is `?from=&to=` (relative as Grafana writes it, "now-6h"; read again at each refresh, so "now" moves)
  const rangeFrom = params.get('from');
  const rangeTo = params.get('to');
  // eslint-disable-next-line react-hooks/exhaustive-deps
  const range = useMemo(() => parseRange(rangeFrom, rangeTo), [rangeFrom, rangeTo, refresh.reload]);
  // A new range starts at page 1, like a filter
  const changeRange = (r: TimeRange) =>
    setParams(
      (p) => {
        const next = withoutPage(p);
        const { from, to } = rangeParams(r);
        next.set('from', from);
        next.set('to', to);
        return next;
      },
      { replace: true }
    );

  // The models the Team filter keeps, and of them the one the Model filter names
  // (the search is not one of them: it narrows the alerts, by their model's or entity's name)
  const teamRowsKept = useMemo(
    () => sortTiles(filterRows(rows, { ...f.filters, q: undefined }, myIds)),
    [rows, f.filters, myIds]
  );
  const kept = useMemo(
    () => (model ? teamRowsKept.filter((r) => r.status.id === model) : teamRowsKept),
    [teamRowsKept, model]
  );
  const firing = useFiringAlerts(kept, refresh.reload, settled && !history);
  // The search narrows by the model's or the entity's name
  const text = searchText(f.filters.q);
  const firingShown = useMemo(
    () => sortAlerts(narrowAlerts(firing.alerts, { severity, entity, text, byModel: true })),
    [firing.alerts, severity, entity, text]
  );

  // The status of a row: resolved in the history, else muted or acknowledged by its open card, else firing
  // (an incident found by its number says itself whether it ended)
  const statusOf = (a: FiringAlert | HistoryAlert) =>
    statusOfAlert(handles, a, a === incident.alertOf && !!incident.found?.ended);
  const sorting = useSort(ALERT_SORT_KEYS);
  const [past, setPast] = useState<{
    key: string;
    alerts: HistoryAlert[];
    at: number;
    notice: string;
    complete: boolean;
  }>();
  const from = range.from.toISOString();
  const to = range.to.toISOString();
  const key = [from, to, refresh.reload, ...kept.map((r) => r.status.id)].join('|');
  useEffect(() => {
    if (!history || !settled) {
      return;
    }
    let live = true;
    // one query per datasource for all its models; each answer shows as it comes
    const answers: DatasourceAlerts[] = [];
    const asks = [...byDatasource(kept)];
    if (asks.length === 0) {
      void Promise.resolve().then(
        () => live && setPast({ key, alerts: [], at: Date.now(), notice: '', complete: true })
      );
    }
    asks.forEach(async ([dsUid, rs]) => {
      answers.push(await readAlerts(dsUid, rs, { from, to }));
      if (live) {
        const alerts = answers.flatMap((a) => a.alerts);
        setPast({
          key,
          alerts,
          at: Date.now(),
          notice: noticeLine(answers),
          complete: listReady(alerts.length, answers.length, asks.length),
        });
      }
    });
    return () => {
      live = false;
    };
    // kept is what key says
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [history, settled, key]);
  const pastShown = useMemo(
    () => narrowAlerts(past?.alerts ?? [], { severity, entity, text, byModel: true }).sort((a, b) => b.fired - a.fired),
    [past, severity, entity, text]
  );
  const pastSorted = sortRows(pastShown, sorting.sort, alertSortBy('history', statusOf));
  const firingSorted = sortRows(firingShown, sorting.sort, alertSortBy('firing', statusOf));

  const pastPage = usePaging(pastSorted, settled && past?.key === key && past.complete);

  const modelOptions = useMemo(
    () => [
      { value: '', label: 'All' },
      ...teamRowsKept.filter((r) => r.status.id).map((r) => ({ value: r.status.id, label: r.status.name })),
    ],
    [teamRowsKept]
  );
  const entityOptions = useMemo(() => {
    const alerts = [...firing.alerts, ...(past?.alerts ?? [])].filter((a) => !model || a.modelId === model);
    return entityChoices(alerts, entity);
  }, [firing.alerts, past, model, entity]);
  const label = (text: string, control: React.ComponentProps<typeof Field>['children']) => (
    <Field label={text} noMargin>
      {control}
    </Field>
  );
  // A row's address opens the alert's drawer on this page, keeping the filters
  const dashboardHref = (modelId: string) => {
    const r = rows.find((x) => x.status.id === modelId);
    return r ? overviewUrl(r.dsUid, modelId) : undefined;
  };
  const drawerHref = (a: { modelId: string; entityName: string; fired: number }) => {
    const next = new URLSearchParams(params);
    ['handle', 'option', 'section', 'fired'].forEach((k) => next.delete(k));
    next.set('alert', alertKey(a));
    return `${APP_PAGE_URLS.alerts}?${next.toString()}`;
  };
  // The alert's drawer: the row of the address (the lists have it), its card, and why it may have none
  const inLists = [...(history ? (past?.alerts ?? []) : []), ...firing.alerts, ...(past?.alerts ?? [])];
  const shown =
    (alertParam ? inLists.find((a) => alertKey(a) === alertParam) : undefined) ??
    (incident.alertOf ? (rowOfIncident(incident.found, inLists) ?? incident.alertOf) : undefined);
  const shownCard =
    handle ??
    (shown && !history && !(shown === incident.alertOf && incident.found?.ended)
      ? handleCardOf(handles, shown.modelId, shown.entityName)
      : undefined);
  // The tenant under a model's name, only when the models have two or more
  const tenantOf = useMemo(() => {
    if (!tenants.multiple) {
      return undefined;
    }
    const byModel = new Map(rows.map((r) => [r.status.id, r.tenantName]));
    return (modelId: string) => byModel.get(modelId);
  }, [tenants.multiple, rows]);
  const typeOf = useMemo(() => {
    const byModel = new Map(rows.map((r) => [r.status.id, r.status.type]));
    return (modelId: string) => byModel.get(modelId);
  }, [rows]);
  const header = (
    <>
      <AlertViews view={history ? 'history' : 'firing'} />
      <SearchBox f={f} placeholder="Search alerts or #123" onEnter={incident.find} />
      <FilterRow>
        <Stack gap={1.5} wrap="wrap" alignItems="center">
          <ModelFilters
            rows={rows}
            myIds={myIds}
            teams={teamRows}
            tenants={tenants.options}
            withState={false}
            teamOnly
            f={f}
            extraDirty={!!severity || !!model || !!entity}
            extraCount={[severity, model, entity].filter(Boolean).length}
            clearKeys={['severity', 'model', 'entity']}
          >
            {label(
              'Severity',
              <Combobox
                width={28}
                options={severityOptions}
                value={severity ?? ''}
                aria-label="Severity"
                isClearable={!!severity}
                onChange={(o: ComboboxOption<string> | null) => setParam('severity', o?.value || undefined)}
              />
            )}
            {label(
              'Model',
              <Combobox
                width={28}
                options={modelOptions}
                value={model ?? ''}
                aria-label="Model"
                isClearable={!!model}
                onChange={(o: ComboboxOption<string> | null) => setParam('model', o?.value || undefined)}
              />
            )}
            {label(
              'Entity',
              <Combobox
                width={28}
                options={entityOptions}
                value={entity ?? ''}
                aria-label="Entity"
                isClearable={!!entity}
                onChange={(o: ComboboxOption<string> | null) => setParam('entity', o?.value || undefined)}
              />
            )}
          </ModelFilters>
        </Stack>
      </FilterRow>
    </>
  );

  return (
    <AppFrame
      page="alerts"
      dashboard={dashboard}
      refresh={{ state: refresh, loading }}
      actions={
        history ? (
          <TimeRangeInput value={range} onChange={changeRange} isReversed={false} showIcon aria-label="Time range" />
        ) : undefined
      }
    >
      {incident.error && (
        <Alert severity="warning" title="" onRemove={incident.dismiss}>
          {incident.error}
        </Alert>
      )}
      {(history ? past?.notice : firing.notice) && (
        <Alert severity="warning" title="" data-testid="alerts-notice">
          {history ? past?.notice : firing.notice}
        </Alert>
      )}
      {error && <ListError error={error} />}
      <HomeBox testId="alerts-box" header={header} footer={history ? pastPage.pager : null}>
        {history ? (
          <AlertList
            alerts={pastPage.rows}
            sorting={sorting}
            mode="history"
            now={past?.at ?? 0}
            onOpen={openAlert}
            href={drawerHref}
            statusOf={statusOf}
            tenantOf={tenantOf}
            ready={settled && past?.key === key && past.complete}
            empty={past?.alerts.length ? 'No alert matches the filters' : 'No alert was raised in the time range'}
          />
        ) : (
          <AlertList
            alerts={firingSorted}
            sorting={sorting}
            mode="firing"
            now={firing.at}
            onOpen={openAlert}
            href={drawerHref}
            statusOf={statusOf}
            tenantOf={tenantOf}
            ready={firing.ready}
            empty={firing.alerts.length ? 'No alert matches the filters' : 'No alert is firing'}
          />
        )}
      </HomeBox>
      {(handle || (alertParam && (shown || (!history && firing.ready)))) && (
        <HandleDrawer
          key={handle ?? alertParam}
          card={shownCard}
          alert={shown}
          readOnly={history || (shown === incident.alertOf && !!incident.found?.ended)}
          status={shown ? statusOf(shown) : undefined}
          option={optionOf(params.get('option'))}
          section={params.get('section') ?? undefined}
          incident={Number(params.get('fired')) || undefined}
          tenantOf={tenantOf}
          typeOf={typeOf}
          modelHref={(id, entity) => modelUrl(id, undefined, entity)}
          onOpenModel={(id, entity) => openModelPage(id, undefined, entity)}
          dashboardHref={dashboardHref}
          onClose={() => openAlert()}
          onChanged={handleChanged}
        />
      )}
    </AppFrame>
  );
}
