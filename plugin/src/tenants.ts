/**
 * The tenants of the models (docs/contributing/design/state-layout.md, the tenant kind): where a model lives. A tenant is known by
 * its key: an Azure tenant ID, the key a custom model's file names (`tenant:`), or `default` for a model without one.
 * The model's status row carries the key (ModelStatus.tenant); the names are the organization's (the app's resource
 * GET tenants and PUT tenants?key=&rev=, saved by Grafana Admins) and, for Azure, what the datasource reads from Azure
 * (best effort, may be empty; it comes with the status row, ModelStatus.tenantName). A name shows in the lists, drawers and cards, the key is what filters, so a rename
 * never changes what a filter or an alert holds. Nothing about tenants shows while the models have fewer than two
 * (multipleTenants).
 */
import { useCallback, useEffect, useMemo, useState } from 'react';
import { appResource, getResource, putResource } from './resource';

import type { Change } from './models';

export const DEFAULT_TENANT = 'default';

/** One tenant the organization named, as GET tenants answers. */
export interface NamedTenant {
  name: string;
  rev: number;
  lastChange?: Change;
}

/** Every name there is for the tenants: the organization's, by key, and Azure's, by key in lower case. */
export interface TenantNames {
  custom: Record<string, NamedTenant>;
  azure: Record<string, string>;
}

export const NO_NAMES: TenantNames = { custom: {}, azure: {} };

/** The key's short form for places that are narrow: an ID's first block, a long key cut. */
export function shortKey(key: string): string {
  if (/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(key)) {
    return `${key.slice(0, 8)}…`;
  }
  return key.length > 28 ? `${key.slice(0, 27)}…` : key;
}

const TENANT_ID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/**
 * What shows for a tenant: your name, else Azure's, else "Default" for Default, else the key a custom model's file
 * wrote (cut when long). A tenant ID nobody named is "": an ID is never read as a name; only the Tenants tab shows it.
 * The same on the cards (pkg/features/tenants Label).
 */
export function tenantLabel(key: string | undefined, names: TenantNames = NO_NAMES): string {
  const k = key || DEFAULT_TENANT;
  const named = names.custom[k]?.name || names.azure[k.toLowerCase()];
  if (named) {
    return named;
  }
  if (k === DEFAULT_TENANT) {
    return 'Default';
  }
  return TENANT_ID.test(k) ? '' : shortKey(k);
}

/** The distinct tenant keys of some models, a model without one in Default. */
export function tenantKeys(models: Array<{ tenant?: string }>): string[] {
  return [...new Set(models.map((m) => m.tenant || DEFAULT_TENANT))];
}

/** Whether tenants show at all: two or more different ones, Default counted. */
export function multipleTenants(keys: string[]): boolean {
  return new Set(keys).size >= 2;
}

/** The Tenant filter's and the Tenants tab's options: key and label, by label (Default last). */
export function tenantOptions(keys: string[], names: TenantNames): Array<{ value: string; label: string }> {
  let unnamed = 0;
  return [...new Set(keys)]
    .map((k) => ({ value: k, label: tenantLabel(k, names) }))
    .map((o) => (o.label ? o : { ...o, label: `Unnamed tenant ${++unnamed}` }))
    .sort((a, b) =>
      a.value === DEFAULT_TENANT ? 1 : b.value === DEFAULT_TENANT ? -1 : a.label.localeCompare(b.label)
    );
}

const base = appResource('tenants');

/** GET tenants: the names the organization gave. */
export async function readTenantNames(): Promise<Record<string, NamedTenant>> {
  const r = await getResource<{ tenants?: Record<string, NamedTenant> }>(base);
  return r?.tenants ?? {};
}

/** PUT tenants: names one tenant (an empty name removes it). The revision is the one read; a stale save is a 409. */
export async function saveTenantName(key: string, name: string, rev: number): Promise<Record<string, NamedTenant>> {
  const r = await putResource<{ tenants?: Record<string, NamedTenant> }>(
    `${base}?key=${encodeURIComponent(key)}&rev=${rev}`,
    { name }
  );
  return r?.tenants ?? {};
}

/** Azure's names for the tenants of some models (their status rows carry it), by tenant key. */
export function azureNamesOf(models: Array<{ tenant?: string; tenantName?: string }>): Record<string, string> {
  const out: Record<string, string> = {};
  for (const m of models) {
    if (m.tenant && m.tenantName) {
      out[m.tenant.toLowerCase()] = m.tenantName;
    }
  }
  return out;
}

/**
 * The names: the organization's, read once (`reload` reads them again), and Azure's, which the models' status rows carry
 * (the datasource reads them from Azure, best effort).
 */
export function useTenantNames(models: Array<{ tenant?: string; tenantName?: string }> | undefined): {
  names: TenantNames;
  reload: () => void;
  loaded: boolean;
} {
  const [custom, setCustom] = useState<Record<string, NamedTenant>>({});
  const [loaded, setLoaded] = useState(false);
  const reload = useCallback(() => {
    readTenantNames()
      .then(setCustom, () => setCustom({}))
      .finally(() => setLoaded(true));
  }, []);
  useEffect(reload, [reload]);
  const azure = useMemo(() => azureNamesOf(models ?? []), [models]);
  const names = useMemo(() => ({ custom, azure }), [custom, azure]);
  return { names, reload, loaded };
}
