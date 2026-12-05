import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { Alert, LinkButton, Stack, Tab, TabsBar } from '@grafana/ui';

import { errorMessage } from '../../backend';
import { AppFrame } from '../../components/AppFrame';
import { CopyLinkButton } from '../../components/CopyLinkButton';
import { APP_PAGE_URLS, modelIdOf, modelUrl, trailOf } from '../../routes';
import { useLeaveGuard } from '../../components/useLeaveGuard';
import { ModelStatus, readModelStatus } from '../../components/AppConfig/status';
import { MaintenanceDrawer } from '../../components/maintenance/MaintenanceDrawer';
import { deleteWindow, endWindow } from '../../components/maintenance/maintenanceResource';
import { appDatasources } from '../../datasourceRoute';
import { useModelName, useModelNames } from '../../modelNames';
import { ModelDetails, readModel } from '../../models';
import { sharePath } from '../../shareLink';
import { listTeams, TeamRow } from '../../teams';
import { NoDatasource } from '../../components/ListStates';
import { LookupNotices } from './LookupNotices';
import { ModelPageTitle } from './ModelPageTitle';
import { ModelSettingsTab } from './ModelSettingsTab';
import { useModelWindows } from './useModelWindows';
import { useCrumbTitles } from './useCrumbTitles';
import { ModelAlertsTab } from './ModelAlertsTab';
import { ModelGraph } from './ModelGraph';
import { ModelCommitments } from './ModelCommitments';
import { ModelMaintenance } from './ModelMaintenance';
import { RESCAN_MS } from './customModel/DefinitionSection';
import { entityUrl, ModelTab, modelTabOf, overviewUrl, withTab } from './models';
import { useModelRows, useRefresh } from './useModelRows';
import { useModelLookup } from './useModelLookup';

/**
 * A model's page, `/a/<app>/models/<model ID>` (the ID URI-encoded; the Models and Commitments lists, the alerts' model
 * buttons and the Diagnostics links open it). The title is the model's type icon, name, state, owner and tenant; the
 * list it belongs to is in the breadcrumb and Open in dashboard (the model's dashboard, in a new tab) is in the
 * toolbar. The tabs: Graph (the first, no `?tab`: ModelGraph, the graph over the entity picked, `&entity=`, with the
 * entity box and a drag grip between), Commitments (`?tab=commitments`: ModelCommitments), Maintenance (ModelMaintenance:
 * this model's windows, Schedule maintenance for the model) and Alerts (ModelAlertsTab: the Alerts page's list for this
 * model); Settings is Notifications (NotificationsSection: the owner, Post alert cards, Alert on, the alerts source of
 * an Azure Monitor health model; one Save) and Teams (TeamsSection: the owner, then a row per team that acts on
 * entities or follows, with its channel). The maintenance drawer opens over the page from the Maintenance tab and from
 * the Graph's entity box. Each box shows the last change under it. The owner team's admins and Grafana Admins change
 * the settings (the backend checks; the page only hides). The title is the model's name (modelNames.ts), never its ID
 * while it loads. The Settings sections stay mounted while another tab shows, so an edit is still there when the
 * viewer comes back. While the model lists are read, or a source failed and the model is not in what the others
 * listed, the page says so and asks again (useModelLookup); "No source lists this model" shows only when every source
 * answered.
 */
export function ModelPage() {
  const id = modelIdOf(useParams()['*']);
  const [params, setParams] = useSearchParams();
  const tab = modelTabOf(params.get('tab'));
  const trail = trailOf(params);
  const datasources = useMemo(() => appDatasources(), []);
  const refresh = useRefresh();
  const navigate = useNavigate();
  // Counts the saves on the page: the rows read the operations again
  const [ownersRead, setOwnersRead] = useState(0);
  const { rows, loaded, loading, failures } = useModelRows(datasources, refresh.reload, ownersRead);
  const row = rows.find((r) => r.status.id.toLowerCase() === id.toLowerCase());
  // Until the rows are read the model's datasource is not known: a read for the wrong one would fail
  // (a source that failed may be the one that has it: no guess then)
  const pending = !!failures?.length && !row;
  const dsUid = row?.dsUid ?? (loaded && !pending ? datasources[0]?.uid : undefined);
  const lookup = useModelLookup({ row: !!row, loaded, loading, pending, reloadNow: refresh.reloadNow, id });
  const name = useModelName(dsUid, id, loaded && !row && !datasources.length);
  const [read, setModel] = useState<ModelDetails>();
  // What was read for another model (this page is reused when a link goes to the next one) is not shown
  const model = read?.id.toLowerCase() === id.toLowerCase() ? read : undefined;
  // What each read answered, with the model it was for: another model's answers are not shown (this page is reused)
  const [errorOf, setError] = useState<{ id: string; text?: string }>();
  const [statusOf, setStatus] = useState<{ id: string; status?: ModelStatus }>();
  const error = errorOf?.id === id ? errorOf.text : undefined;
  const status = statusOf?.id === id ? statusOf.status : undefined;
  const [teams, setTeams] = useState<TeamRow[]>([]);
  const { windows, maintenance, setMaintenance, acting, actionError, act, removeFromWindow, windowsChanged } =
    useModelWindows(id, refresh.reload);
  const [dirty, setDirty] = useState<Record<string, boolean>>({});
  const flag = useMemo(() => {
    const make = (key: string) => (on: boolean) => setDirty((d) => (d[key] === on ? d : { ...d, [key]: on }));
    return {
      settings: make('settings'),
      subscriptions: make('subscriptions'),
      maintenance: make('maintenance'),
    };
  }, []);
  const anyDirty = Object.values(dirty).some(Boolean);
  // Leaving the page with an unsaved box asks first
  const leave = useLeaveGuard(anyDirty, 'model');

  useEffect(() => {
    readModel(id).then(
      (m) => {
        setModel(m);
        setError({ id });
      },
      (e) => setError({ id, text: errorMessage(e) })
    );
    listTeams().then(setTeams, () => setTeams([]));
  }, [id]);
  useEffect(() => {
    // The datasource can change while the rows load: a read for the old one is dropped
    let live = true;
    if (dsUid) {
      readModelStatus(dsUid).then(
        (r) => live && setStatus({ id, status: r.models.find((m) => m.id.toLowerCase() === id.toLowerCase()) }),
        () => undefined
      );
    }
    return () => {
      live = false;
    };
  }, [dsUid, id, model?.owner, model?.settings.notifications, refresh.reload]);
  const changed = useCallback((m: ModelDetails) => {
    setModel(m);
    setOwnersRead((n) => n + 1);
  }, []);

  const onTab = (t: ModelTab) => setParams((p) => withTab(p, t));
  // The way here: Models, then each model the graph's context was followed from, with the card that led on
  const trailNames = useModelNames(
    dsUid,
    trail.map((t) => t.modelId)
  );
  // One crumb a step, the model's name (the card that led on is its tooltip), back to that model with the card picked
  const steps = trail.map((t, i) => ({
    label: trailNames[i],
    href: modelUrl(t.modelId, undefined, t.entity, trail.slice(0, i)),
    via: t.via,
  }));
  const crumbs = [
    { label: 'Models', href: APP_PAGE_URLS.models },
    ...steps.map(({ label, href }) => ({ label, href })),
  ];
  useCrumbTitles(steps.flatMap((x): Array<[string, string]> => (x.via ? [[x.href, `via ${x.via}`]] : [])));
  const unknown = loaded && !row && !datasources.length;
  const title = <ModelPageTitle id={id} row={row} status={status} name={name} />;
  const entity = tab === 'graph' ? (params.get('entity') ?? undefined) : undefined;
  // The dashboard of the model, with the entity picked on the Graph
  const dashboardHref = dsUid ? (entity ? entityUrl(dsUid, id, entity) : overviewUrl(dsUid, id)) : undefined;

  return (
    <AppFrame
      name={name}
      title={title}
      back={crumbs}
      noSettings
      beforeRefresh={<CopyLinkButton path={sharePath(id, params)} />}
      refresh={{ state: refresh, loading }}
      actions={
        dashboardHref && (
          <LinkButton
            href={dashboardHref}
            target="_blank"
            rel="noopener noreferrer"
            variant="secondary"
            icon="apps"
            tooltip="Opens the dashboard in a new tab"
            data-testid="model-open-dashboard"
          >
            Open in dashboard
          </LinkButton>
        )
      }
    >
      <TabsBar>
        <Tab label="Graph" active={tab === 'graph'} onChangeTab={() => onTab('graph')} />
        <Tab label="Commitments" active={tab === 'commitments'} onChangeTab={() => onTab('commitments')} />
        <Tab label="Maintenance" active={tab === 'maintenance'} onChangeTab={() => onTab('maintenance')} />
        <Tab label="Alerts" active={tab === 'alerts'} onChangeTab={() => onTab('alerts')} />
        <Tab label="Settings" active={tab === 'settings'} onChangeTab={() => onTab('settings')} />
      </TabsBar>
      {leave}
      <Stack direction="column" gap={2}>
        {unknown && <NoDatasource />}
        <LookupNotices state={lookup.state} failures={failures} />
        {error && (
          <Alert severity="error" title="Can't read the model">
            {error}
          </Alert>
        )}
        {tab === 'commitments' && <ModelCommitments id={id} dsUid={dsUid} reload={refresh.reload} />}
        {tab === 'maintenance' && (
          <>
            <ModelMaintenance
              id={id}
              name={name}
              windows={windows}
              onSchedule={() => setMaintenance({})}
              actions={{
                busy: acting,
                onEdit: (w) => setMaintenance({ edit: w }),
                onEnd: (w) => act(() => endWindow(w.id)),
                onDelete: (w) => act(() => deleteWindow(w.id)),
                onRemove: removeFromWindow,
              }}
            />
            {actionError && (
              <Alert severity="error" title="Maintenance">
                {actionError}
              </Alert>
            )}
          </>
        )}
        {tab === 'graph' && dsUid && (
          <ModelGraph
            key={id}
            id={id}
            dsUid={dsUid}
            name={name}
            entity={entity}
            trail={trail}
            reload={refresh.reload}
            onEntity={(entity) =>
              setParams(
                (p) => {
                  const next = new URLSearchParams(p);
                  if (entity) {
                    next.set('entity', entity);
                  } else {
                    next.delete('entity');
                  }
                  return next;
                },
                { replace: true }
              )
            }
            onSchedule={(entity) => setMaintenance({ entity })}
          />
        )}
        {tab === 'alerts' && dsUid && (
          <ModelAlertsTab id={id} dsUid={dsUid} name={name} row={row} reload={refresh.reload} />
        )}
        <ModelSettingsTab
          hidden={tab !== 'settings'}
          model={model}
          error={error}
          azure={!!status?.alertsChoice}
          teams={teams}
          name={name}
          dsUid={dsUid}
          onSaved={changed}
          onDirty={flag}
          onDefinitionChanged={() => {
            refresh.reloadNow();
            // The source rescans its models every 10 s: read again once it has
            window.setTimeout(refresh.reloadNow, RESCAN_MS);
          }}
          onDeleted={() => navigate(APP_PAGE_URLS.models)}
        />
      </Stack>
      {maintenance && (
        <MaintenanceDrawer
          key={maintenance.edit?.id ?? maintenance.entity ?? 'new'}
          window={maintenance.edit}
          initialModel={id}
          initialEntity={maintenance.entity}
          onClose={() => setMaintenance(undefined)}
          onDirty={flag.maintenance}
          onSaved={() => {
            setMaintenance(undefined);
            windowsChanged();
          }}
        />
      )}
    </AppFrame>
  );
}
