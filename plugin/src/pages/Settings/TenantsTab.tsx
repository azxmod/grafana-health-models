import React, { useMemo, useState } from 'react';
import { css } from '@emotion/css';
import { GrafanaTheme2, OrgRole } from '@grafana/data';
import { config } from '@grafana/runtime';
import { Alert, Button, EmptyState, IconButton, Input, Stack, Text, useStyles2 } from '@grafana/ui';

import { useSave } from '../../components/useSave';
import { sortRows, tableGrid, tableHead, tableHeader, tableList, tableRow } from '../../components/listTable';
import { SortHead } from '../../components/SortHead';
import { useSort } from '../../components/useSort';
import { appDatasources } from '../../datasourceRoute';
import { lastChangeText } from '../../models';
import { DEFAULT_TENANT, NamedTenant, saveTenantName, shortKey, tenantLabel } from '../../tenants';
import { useModelRows, useRefresh } from '../Models/useModelRows';
import { PlaceholderRows } from '../../components/HomeBox';

/** The columns; the Azure name's only with a tenant Azure named. */
const columns = (withAzure: boolean) =>
  `minmax(130px, 1fr) ${withAzure ? 'minmax(130px, 1fr) ' : ''}minmax(300px, 1.8fr) 70px minmax(140px, 1fr) minmax(150px, 1fr) 28px`;

/** One tenant the models are in, with what is known of it. */
export interface TenantRowData {
  key: string;
  /** Azure's name for it, when the datasources got it. */
  azure?: string;
  custom?: NamedTenant;
  models: number;
  /** The names of the datasources that list its models. */
  datasources: string[];
}

/** The tenant list's sortable columns (`?sort=`). */
const TENANT_SORT_KEYS = ['tenant', 'azure', 'name', 'models', 'datasources', 'change'] as const;

/** The tenants seen, from the model rows: Default first, then by shown name. */
export function tenantRows(
  rows: Array<{ tenant: string; dsUid: string; status: { id: string } }>,
  dsNames: Record<string, string>,
  custom: Record<string, NamedTenant>,
  azure: Record<string, string>
): TenantRowData[] {
  const by = new Map<string, { models: number; ds: Set<string> }>();
  for (const r of rows.filter((x) => x.status.id)) {
    const e = by.get(r.tenant) ?? { models: 0, ds: new Set<string>() };
    e.models++;
    e.ds.add(dsNames[r.dsUid] ?? r.dsUid);
    by.set(r.tenant, e);
  }
  // A tenant that was named stays a row when no model is in it now
  for (const k of Object.keys(custom)) {
    if (!by.has(k)) {
      by.set(k, { models: 0, ds: new Set() });
    }
  }
  const names = { custom, azure };
  return [...by.entries()]
    .map(([key, e]) => ({
      key,
      azure: azure[key.toLowerCase()],
      custom: custom[key],
      models: e.models,
      datasources: [...e.ds].sort(),
    }))
    .sort((a, b) =>
      a.key === DEFAULT_TENANT
        ? -1
        : b.key === DEFAULT_TENANT
          ? 1
          : (tenantLabel(a.key, names) || a.key).localeCompare(tenantLabel(b.key, names) || b.key)
    );
}

/**
 * The Tenants tab of the Settings page (`?tab=tenants`): a row per tenant the models are in (Default for a model with none):
 * its key (short for an ID), Azure's name when the datasources got it, the organization's name (the one the lists, drawers
 * and cards show; Grafana Admins change it, an empty name removes it), the number of models and the datasources that list
 * them. Without a name of its own a tenant shows Azure's name, else its key shortened.
 */
export function TenantsTab() {
  const s = useStyles2(getStyles);
  const isAdmin = config.bootData.user.orgRole === OrgRole.Admin;
  const datasources = useMemo(() => appDatasources(), []);
  const refresh = useRefresh();
  const { rows, loaded, tenantNames } = useModelRows(datasources, refresh.reload, 0);
  const dsNames = useMemo(() => Object.fromEntries(datasources.map((d) => [d.uid, d.name])), [datasources]);
  const sorting = useSort(TENANT_SORT_KEYS);
  const list = useMemo(
    () =>
      sortRows(tenantRows(rows, dsNames, tenantNames.names.custom, tenantNames.names.azure), sorting.sort, {
        tenant: (t) => (t.key === DEFAULT_TENANT ? 'default' : t.key),
        azure: (t) => t.azure,
        name: (t) => t.custom?.name,
        models: (t) => t.models,
        datasources: (t) => t.datasources.join(', '),
        change: (t) => (t.custom?.lastChange?.at ? Date.parse(t.custom.lastChange.at) : undefined),
      }),
    [rows, dsNames, tenantNames.names, sorting.sort]
  );
  const [editing, setEditing] = useState<string>();
  const [text, setText] = useState('');
  const { busy, error, setError, run } = useSave<{ tenants?: Record<string, NamedTenant> }>();
  const edit = (t: TenantRowData) => {
    setEditing(t.key);
    setText(t.custom?.name ?? '');
    setError(undefined);
  };
  const save = async (t: TenantRowData) => {
    const done = await run(() => saveTenantName(t.key, text.trim(), t.custom?.rev ?? 0));
    // A save that lost shows the names as the other person left them
    if (done.ok || done.conflict) {
      setEditing(undefined);
      tenantNames.reload();
    }
  };
  const names = tenantNames.names;
  const withAzure = list.some((t) => t.azure);
  const grid = { gridTemplateColumns: columns(withAzure) };
  return (
    <div data-testid="tenants-tab">
      {error && (
        <Alert severity="error" title="Not saved" onRemove={() => setError(undefined)}>
          {error}
        </Alert>
      )}
      {!isAdmin && <Text color="secondary">Only Grafana Admins can name the tenants.</Text>}
      {!loaded || !tenantNames.loaded ? (
        <PlaceholderRows />
      ) : list.length ? (
        <div data-testid="tenant-list">
          <div className={`${s.grid} ${s.header}`} style={grid}>
            {(
              [
                ['tenant', 'Tenant'],
                ...(withAzure ? [['azure', 'Name in Azure']] : []),
                ['name', 'Your name'],
                ['models', 'Models'],
                ['datasources', 'Datasources'],
                ['change', 'Last change'],
              ] as Array<[string, string]>
            ).map(([key, label]) => (
              <SortHead key={key} col={key} label={label} sorting={sorting} className={s.head} />
            ))}
            <span />
          </div>
          <ul className={s.list}>
            {list.map((t) => (
              <li key={t.key} className={`${s.grid} ${s.row}`} style={grid} data-testid="tenant-row">
                <span className={s.clip} title={t.key} data-testid="tenant-key">
                  {t.key === DEFAULT_TENANT ? 'default' : shortKey(t.key)}
                </span>
                {withAzure && (
                  <span className={s.clip} data-testid="tenant-azure-name">
                    {t.azure ? <Text>{t.azure}</Text> : <Text color="secondary">—</Text>}
                  </span>
                )}
                <span className={s.cell} data-testid="tenant-name">
                  {editing === t.key ? (
                    <Stack gap={1} alignItems="center" wrap="nowrap">
                      <Input
                        value={text}
                        autoFocus
                        width={18}
                        maxLength={80}
                        aria-label={`Name of ${tenantLabel(t.key, names) || shortKey(t.key)}`}
                        placeholder={t.azure ?? (tenantLabel(t.key) || shortKey(t.key))}
                        onChange={(e) => setText(e.currentTarget.value)}
                        onKeyDown={(e) => {
                          if (e.key === 'Enter') {
                            save(t);
                          } else if (e.key === 'Escape') {
                            setEditing(undefined);
                          }
                        }}
                      />
                      <Button size="sm" variant="secondary" disabled={busy} onClick={() => save(t)}>
                        Save
                      </Button>
                      <Button size="sm" variant="secondary" fill="text" onClick={() => setEditing(undefined)}>
                        Cancel
                      </Button>
                    </Stack>
                  ) : (
                    <Stack gap={1} alignItems="center" wrap="nowrap">
                      {t.custom?.name ? (
                        <Text>{t.custom.name}</Text>
                      ) : t.key === DEFAULT_TENANT ? (
                        <Text>Default</Text>
                      ) : (
                        <Text color="secondary">Not named</Text>
                      )}
                      {isAdmin && (
                        <Button
                          size="sm"
                          variant="secondary"
                          fill="text"
                          icon="pen"
                          aria-label={`Rename ${tenantLabel(t.key, names) || shortKey(t.key)}`}
                          tooltip="Rename"
                          onClick={() => edit(t)}
                        />
                      )}
                    </Stack>
                  )}
                </span>
                <span className={s.cell}>
                  <Text>{t.models}</Text>
                </span>
                <span className={s.clip} title={t.datasources.join(', ')}>
                  <Text color="secondary">{t.datasources.join(', ')}</Text>
                </span>
                <span className={s.clip}>
                  <Text variant="bodySmall" color="secondary">
                    {lastChangeText(t.custom?.lastChange) ?? ''}
                  </Text>
                </span>
                <span className={s.cog}>
                  {isAdmin && (
                    <IconButton
                      name="cog"
                      tooltip="Tenant settings: its name"
                      aria-label={`Settings of ${tenantLabel(t.key, names) || shortKey(t.key)}`}
                      onClick={() => edit(t)}
                    />
                  )}
                </span>
              </li>
            ))}
          </ul>
        </div>
      ) : (
        <EmptyState variant="not-found" message="No tenants">
          No model is listed yet.
        </EmptyState>
      )}
    </div>
  );
}

const getStyles = (theme: GrafanaTheme2) => ({
  list: css(tableList()),
  grid: css(tableGrid(theme)),
  row: css(tableRow(theme)),
  header: css(tableHeader(theme)),
  head: css(tableHead(theme)),
  cell: css({ display: 'flex', alignItems: 'center', minWidth: 0 }),
  cog: css({ display: 'flex', justifyContent: 'center' }),
  clip: css({ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', minWidth: 0 }),
});
