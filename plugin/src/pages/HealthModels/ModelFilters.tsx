import React, { useEffect, useMemo, useState } from 'react';
import { OrgRole } from '@grafana/data';
import { config, usePluginUserStorage } from '@grafana/runtime';
import { useSearchParams } from 'react-router-dom';

import { Badge, Button, Combobox, ComboboxOption, Field, FilterInput, Stack, Text, Toggletip } from '@grafana/ui';

import { withoutPage } from '../../components/paging';

import type { Row, TeamName } from '../Models/row';
import { defaultTeamFilter, Filters, teamOptionsOf, validTeamFilter } from './filter';

/** The viewer's Team filter, kept in Grafana's user storage for the plugin, shared by the lists that filter by team. */
const TEAM_FILTER_KEY = 'healthTeamFilter';
const STATES = ['Healthy', 'Degraded', 'Unhealthy', 'Unknown'];

/** The viewer's Tenant filter: one value for every page, kept like the Team filter. */
const TENANT_FILTER_KEY = 'healthTenantFilter';

/** The tenants as the Tenant filter offers them: the key it holds and the name it shows. */
export interface TenantOption {
  value: string;
  label: string;
}

/**
 * The filters of a models list (the root's Health models and the Models page): Tenant (with two or more; one value for
 * every page, kept per viewer), Team (My teams, All, No owner, one team; kept per viewer), Type, State (where the list
 * shows it). ready is false until the stored Team and Tenant filters are read. `tenantKeys` are the tenants the models
 * have: a Tenant choice that is none of them (or any with fewer than two) filters nothing.
 */
export function useModelFilters(myIds: string[], teams: TeamName[], tenantKeys: string[] = []) {
  const storage = usePluginUserStorage();
  const isAdmin = config.bootData.user.orgRole === OrgRole.Admin;
  const [params, setParams] = useSearchParams();
  const [stored, setStored] = useState<string>();
  const [storedTenant, setStoredTenant] = useState<string>();
  const [ready, setReady] = useState(false);
  useEffect(() => {
    Promise.all([
      storage.getItem(TEAM_FILTER_KEY).then((v) => setStored(v || undefined)),
      storage.getItem(TENANT_FILTER_KEY).then((v) => setStoredTenant(v || undefined)),
    ])
      .catch(() => undefined)
      .finally(() => setReady(true));
    // The storage object is the plugin's, the same for the page's life
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  // Every filter is a URL parameter, so a link carries it: `?team=`, `?tenant=`, `?type=`, `?state=`. The URL wins over
  // the Team choice saved for the viewer, which only applies when the URL has none.
  const setParam = (key: string, value?: string) =>
    setParams(
      (p) => {
        const next = withoutPage(p);
        if (value) {
          next.set(key, value);
        } else {
          next.delete(key);
        }
        return next;
      },
      { replace: true }
    );
  const fallback = defaultTeamFilter(isAdmin, myIds);
  const urlTeam = params.get('team') ?? undefined;
  const team = validTeamFilter(
    urlTeam ?? stored,
    teams.map((t) => t.id),
    myIds,
    fallback
  );
  // The tenant: the URL's, else the viewer's saved one; only one of the tenants there are, and only from two of them
  const askedTenant = params.get('tenant') ?? storedTenant;
  const tenant = tenantKeys.length > 1 && askedTenant && tenantKeys.includes(askedTenant) ? askedTenant : undefined;
  const type = params.get('type') ?? undefined;
  const state = params.get('state') ?? undefined;
  const q = params.get('q') ?? undefined;
  const setTeam = (v: string) => {
    setStored(v);
    storage.setItem(TEAM_FILTER_KEY, v).catch(() => undefined);
    setParam('team', v);
  };
  const setTenant = (v?: string) => {
    setStoredTenant(v);
    storage.setItem(TENANT_FILTER_KEY, v ?? '').catch(() => undefined);
    setParam('tenant', undefined);
  };
  const filters: Filters = { team, tenant, type, state, q };
  // Every filter back to its default: out of the URL, and the saved Team choice cleared (the default rule applies again)
  const clear = (extraKeys: string[] = []) => {
    setStored(undefined);
    storage.setItem(TEAM_FILTER_KEY, '').catch(() => undefined);
    setStoredTenant(undefined);
    storage.setItem(TENANT_FILTER_KEY, '').catch(() => undefined);
    setParams(
      (p) => {
        const next = withoutPage(p);
        ['team', 'tenant', 'type', 'state', 'q', ...extraKeys].forEach((k) => next.delete(k));
        return next;
      },
      { replace: true }
    );
  };
  // At the defaults by value: a `?team=all` that an Admin's default already is, is not a filter
  // Only the Team filter back to its default rule (the × of its select)
  const clearTeam = () => {
    setStored(undefined);
    storage.setItem(TEAM_FILTER_KEY, '').catch(() => undefined);
    setParam('team', undefined);
  };
  const isDefault = team === fallback && !tenant && !type && !state && !q;
  return {
    ready,
    filters,
    setTeam,
    setTenant,
    setType: (v?: string) => setParam('type', v),
    setState: (v?: string) => setParam('state', v),
    setQ: (v: string) => setParam('q', v || undefined),
    clear,
    clearTeam,
    fallback,
    isDefault,
  };
}

interface Props {
  rows: Row[];
  myIds: string[];
  teams: TeamName[];
  /** The tenants of the models; the filter shows with two or more. */
  tenants: TenantOption[];
  /** Whether to offer the State filter (the lists that show the state). */
  withState: boolean;
  /** Only the Team filter (the Maintenance page's). */
  teamOnly?: boolean;
  f: ReturnType<typeof useModelFilters>;
  /** The page's own filters (Alerts: Severity and Model) differ from their defaults, and how to clear them. */
  extraDirty?: boolean;
  /** How many of the page's own filters are set: the count on the Filters button. */
  extraCount?: number;
  /** The URL parameters of the page's own filters, which Clear removes with the others (in one update). */
  clearKeys?: string[];
  /** The page's own filters, in the Filters panel after Type and State (Alerts: Severity, Model, Entity), as Fields. */
  children?: React.ReactNode;
}

/**
 * The filter row of a models list: no label above each select, but its name in front of it (the select keeps its
 * aria-label), so the row fits in a box's header beside the tabs.
 */
export function ModelFilters({
  rows,
  myIds,
  teams,
  tenants,
  withState,
  teamOnly,
  f,
  extraDirty,
  extraCount,
  clearKeys,
  children,
}: Props) {
  const { team, tenant, type, state } = f.filters;
  const types = [...new Set(rows.map((r) => r.status.type).filter(Boolean))].sort();
  // The Combobox restarts its search when its options change identity, and the rows arrive in several steps while
  // someone is typing: the options are rebuilt only when what they list changes
  const unowned = rows.some((r) => !r.owner);
  const myKey = myIds.join(',');
  const teamsKey = JSON.stringify(teams.map((t) => [t.id, t.name]));
  const options = useMemo(
    () =>
      teamOptionsOf(
        unowned,
        myKey ? myKey.split(',') : [],
        JSON.parse(teamsKey).map(([id, name]: string[]) => ({ id, name })),
        team
      ),
    [unowned, myKey, teamsKey, team]
  );
  const teamValue = options.some((o) => o.value === team) ? team : null;
  const field = (label: string, control: React.ReactNode) => (
    <Stack gap={1} alignItems="center" wrap="nowrap">
      <Text variant="bodySmall" color="secondary">
        {label}
      </Text>
      {control}
    </Stack>
  );
  return (
    <Stack gap={1.5} wrap="wrap" alignItems="center">
      {tenants.length > 1 &&
        field(
          'Tenant',
          <Combobox
            width={12}
            options={tenants}
            value={tenant ?? null}
            placeholder="All"
            isClearable
            aria-label="Tenant"
            onChange={(o) => f.setTenant(o?.value)}
          />
        )}
      {field(
        'Team',
        <Combobox
          width={12}
          options={options}
          value={teamValue}
          aria-label="Team"
          isClearable={team !== f.fallback}
          onChange={(o: ComboboxOption<string> | null) => (o ? f.setTeam(o.value) : f.clearTeam())}
        />
      )}
      {
        <FiltersButton
          empty={teamOnly && !children}
          count={(type ? 1 : 0) + (withState && state ? 1 : 0) + (extraCount ?? 0)}
        >
          {!teamOnly && (
            <Field label="Type" noMargin>
              <Combobox
                width={28}
                options={types.map((t) => ({ value: t, label: t }))}
                value={type ?? null}
                placeholder="All"
                isClearable
                aria-label="Type"
                onChange={(o) => f.setType(o?.value)}
              />
            </Field>
          )}
          {!teamOnly && withState && (
            <Field label="State" noMargin>
              <Combobox
                width={28}
                options={STATES.map((t) => ({ value: t, label: t }))}
                value={state ?? null}
                placeholder="All"
                isClearable
                aria-label="State"
                onChange={(o) => f.setState(o?.value)}
              />
            </Field>
          )}
          {children}
        </FiltersButton>
      }
      <ClearFilters
        disabled={f.isDefault && !extraDirty}
        onClick={() => {
          f.clear(clearKeys);
        }}
      />
    </Stack>
  );
}

/**
 * Clear ("Clear filters" in its tooltip and name), the last button of a filter row on every list and view: always there, so nothing shifts, and disabled
 * while every filter of the row is at its default.
 */
export function ClearFilters({ disabled, onClick }: { disabled: boolean; onClick: () => void }) {
  return (
    <Button
      variant="secondary"
      fill="text"
      icon="times"
      disabled={disabled}
      onClick={onClick}
      aria-label="Clear filters"
      tooltip="Clear filters"
    >
      Clear
    </Button>
  );
}

/**
 * The less-used filters behind one secondary button, "Filters" with the count of those that are set. It opens a small
 * panel (a Toggletip) with each filter as a Field above its select; the panel stays open while one is chosen.
 */
export function FiltersButton({
  count,
  empty,
  children,
}: {
  count: number;
  empty?: boolean;
  children: React.ReactNode;
}) {
  const [open, setOpen] = useState(false);
  // Nothing behind it: no button
  if (empty) {
    return null;
  }
  return (
    <Toggletip
      show={open}
      onClose={() => setOpen(false)}
      onOpen={() => setOpen(true)}
      closeButton={false}
      placement="bottom-end"
      content={
        <div data-testid="filters-panel" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
          {children}
        </div>
      }
    >
      <Button variant="secondary" icon="filter" aria-label={count ? `Filters, ${count} set` : 'Filters'}>
        Filters
        {count > 0 && <Badge text={String(count)} color="blue" />}
      </Button>
    </Toggletip>
  );
}

/** The search box's width, the same on every page: wide enough for its longest placeholder. */
export const SEARCH_WIDTH = 24;

/**
 * The search box at the left of a list's filter row (after the view switch or the sentence): its text is the `?q=`
 * filter, narrowing the list as you type. `onEnter` is Enter in the box (Alerts: `#123` opens the incident).
 */
export function SearchBox({
  f,
  placeholder,
  onEnter,
}: {
  f: ReturnType<typeof useModelFilters>;
  placeholder: string;
  onEnter?: (text: string) => void;
}) {
  return (
    <FilterInput
      width={SEARCH_WIDTH}
      value={f.filters.q ?? ''}
      placeholder={placeholder}
      aria-label="Search"
      escapeRegex={false}
      onChange={f.setQ}
      onKeyDown={(e) => e.key === 'Enter' && onEnter?.(e.currentTarget.value)}
    />
  );
}
