import { useEffect, useMemo, useState } from 'react';
import { rangeUtil } from '@grafana/data';
import { locationService } from '@grafana/runtime';

import { laterChange, modelEntry, roleIn } from '../../models';
import { useFavorites, useOwnDefault } from '../../ownDefault';
import { AppSettings, forgetAppSettings, getAppSettings } from '../../settings';
import { listTeams, TeamRow } from '../../teams';
import { overviewUrl } from './models';
import type { Row } from './row';
import { useMyTeams } from './mine';
import { useModels } from './useModels';
import { multipleTenants, tenantKeys, tenantLabel, tenantOptions, useTenantNames } from '../../tenants';

/** Auto-refresh intervals: every model is read on each one, so nothing under a minute. */
export const REFRESH_INTERVALS = ['1m', '5m', '15m', '30m', '1h'];
export const DEFAULT_REFRESH = '1m';

/** The auto-refresh interval, in the URL as on dashboards (`refresh=5m`, `refresh=off`); none there is the default. */
export function useRefresh(): {
  reload: number;
  reloadNow: () => void;
  interval: string;
  setInterval: (i: string) => void;
} {
  const [reload, setReload] = useState(0);
  const [interval, setIntervalState] = useState(
    () => locationService.getSearchObject().refresh?.toString() || DEFAULT_REFRESH
  );
  useEffect(() => {
    const ms = interval && REFRESH_INTERVALS.includes(interval) ? rangeUtil.intervalToMs(interval) : 0;
    if (!ms) {
      return;
    }
    const timer = window.setInterval(() => setReload((r) => r + 1), ms);
    return () => window.clearInterval(timer);
  }, [interval]);
  return {
    reload,
    reloadNow: () => setReload((r) => r + 1),
    interval,
    setInterval: (i) => {
      setIntervalState(i || 'off');
      locationService.partial({ refresh: i === DEFAULT_REFRESH ? null : i || 'off' }, true);
    },
  };
}

/** The list pages' Dashboard button: the Health model dashboard on the viewer's default model, else the first model; none without a model. */
export function useDashboardLink(rows: Row[]): string | undefined {
  const row = rows.find((r) => r.isDefault && r.status.id) ?? rows.find((r) => r.status.id);
  return row ? overviewUrl(row.dsUid, row.status.id) : undefined;
}

/**
 * The rows both model lists show: every model of every tenant with its owner, the teams subscribed, the
 * viewer's role, whether it notifies and the viewer's favorite and default marks. `ownersRead` reads the owners again (after Take it).
 */
export function useModelRows(datasources: Array<{ uid: string; name: string }>, reload: number, ownersRead: number) {
  const [settings, setSettings] = useState<AppSettings>({});
  const [teamRows, setTeamRows] = useState<TeamRow[]>([]);
  const [teamsRead, setTeamsRead] = useState(false);
  const { models, error, failures, loading, loaded } = useModels(datasources, reload);
  const mine = useMyTeams();
  const statuses = useMemo(() => models.map((m) => m.status), [models]);
  const tenantNames = useTenantNames(statuses);
  const [own, setDefault] = useOwnDefault();
  const { list: favorites, loaded: favoritesLoaded, toggle: toggleFavorite } = useFavorites();
  useEffect(() => {
    // getAppSettings keeps its first read: after a save or Take it, read the operations again
    if (ownersRead > 0) {
      forgetAppSettings();
    }
    getAppSettings().then(setSettings);
    listTeams()
      .then(
        (t) => {
          setTeamRows(t);
        },
        () => {
          setTeamRows([]);
        }
      )
      .finally(() => setTeamsRead(true));
  }, [ownersRead]);
  const teamNames = useMemo(() => Object.fromEntries(teamRows.map((t) => [t.id, t.name])), [teamRows]);

  // Two or more tenants among the models that can be told apart (a file that doesn't validate has none)
  const multiple = useMemo(
    () =>
      multipleTenants(tenantKeys((models ?? []).filter((m) => m.status.id).map((m) => ({ tenant: m.status.tenant })))),
    [models]
  );
  const rows = useMemo<Row[]>(() => {
    const nameOf = (id: string) => ({ id, name: teamNames[id] ?? `Team ${id}` });
    return (models ?? [])
      .map(({ status: m, dsUid }) => {
        const entry = modelEntry(settings.models, m.id);
        const subs = Object.entries(entry.subscriptions ?? {});
        const act = subs.filter(([, sub]) => sub.kind === 'assigned').map(([t]) => t);
        const following = subs.filter(([, sub]) => sub.kind === 'following').map(([t]) => t);
        return {
          status: m,
          dsUid,
          tenant: m.tenant || 'default',
          tenantName: tenantLabel(m.tenant, tenantNames.names),
          tenantShown: multiple,
          owner: entry.owner ? nameOf(entry.owner) : undefined,
          subscribed: act.map(nameOf),
          following: following.map(nameOf),
          teamIds: [...(entry.owner ? [entry.owner] : []), ...subs.map(([t]) => t)],
          silent: entry.notifications === false,
          role: mine ? roleIn(entry, mine) : undefined,
          lastChange: laterChange(entry.lastChange, entry.ownerChange),
          favorite: favorites.some((f) => f.toLowerCase() === m.id.toLowerCase()),
          onFavorite: toggleFavorite,
          isDefault: !!own && own.toLowerCase() === m.id.toLowerCase(),
          onDefault: setDefault,
        };
      })
      .sort((a, b) => a.status.name.localeCompare(b.status.name));
  }, [models, settings, teamNames, own, setDefault, favorites, toggleFavorite, mine, tenantNames.names, multiple]);

  // The tenants of the models that can be told apart, and whether the pages show them at all (two or more)
  const tenants = useMemo(() => {
    const keys = tenantKeys(rows.filter((r) => r.status.id).map((r) => ({ tenant: r.tenant })));
    return { keys, multiple: multipleTenants(keys), options: tenantOptions(keys, tenantNames.names) };
  }, [rows, tenantNames.names]);

  return {
    rows,
    tenants,
    tenantNames,
    settings,
    models,
    error,
    failures,
    loading,
    loaded,
    teamRows,
    teamsRead,
    mine,
    favoritesLoaded,
  };
}
