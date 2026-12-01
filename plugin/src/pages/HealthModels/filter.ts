import type { Row } from '../Models/row';

/** The Team filter: the viewer's teams' models, every model, the models without an owner, or one team's (its ID). */
export const MINE = 'mine';
export const ALL = 'all';
/** Models without an owner, whatever subscribes to them. */
export const NONE = 'none';

export interface Filters {
  /** MINE, ALL, NONE or a Grafana team ID. */
  team: string;
  /** A tenant key (src/tenants.ts); none: every tenant. */
  tenant?: string;
  type?: string;
  state?: string;
  /** The search text (`?q=`): a model whose name contains it, whatever the case. */
  q?: string;
}

/** Whether any of the texts contains the search text (case-insensitive); an empty search matches everything. */
export function matchesSearch(q: string | undefined, ...texts: Array<string | undefined>): boolean {
  const needle = (q ?? '').trim().toLowerCase();
  return !needle || texts.some((t) => (t ?? '').toLowerCase().includes(needle));
}

/** The text a search narrows by: `#123` is an incident number (the Alerts search opens it), not a name. */
export const searchText = (q: string | undefined): string => ((q ?? '').trim().startsWith('#') ? '' : (q ?? ''));

/** Mine for people in a team, All for Grafana Admins and for people in no team. A saved choice wins over it. */
export function defaultTeamFilter(isAdmin: boolean, myTeamIds: string[]): string {
  return isAdmin || myTeamIds.length === 0 ? ALL : MINE;
}

/** A stored Team filter that is still valid: a team that is gone, or Mine for someone in no team, falls back. */
export function validTeamFilter(stored: string | undefined, teamIds: string[], myTeamIds: string[], fallback: string) {
  if (
    stored === ALL ||
    stored === NONE ||
    (stored === MINE && myTeamIds.length > 0) ||
    (stored && teamIds.includes(stored))
  ) {
    return stored;
  }
  return fallback;
}

/** Whether the model has a problem: where its cards go, or a model that can't be read. */

/** The rows the filters keep: a model belongs to a team that owns, acts on or follows it. */
export function filterRows(rows: Row[], f: Filters, myTeamIds: string[]): Row[] {
  return rows.filter((r) => {
    const byTeam =
      f.team === ALL ||
      (f.team === NONE
        ? !r.owner
        : f.team === MINE
          ? r.teamIds.some((t) => myTeamIds.includes(t))
          : r.teamIds.includes(f.team));
    if (!byTeam) {
      return false;
    }
    return (
      (!f.tenant || r.tenant === f.tenant) &&
      (!f.type || r.status.type === f.type) &&
      (!f.state || r.status.state === f.state) &&
      matchesSearch(searchText(f.q), r.status.name)
    );
  });
}

/** The Favorites toggle's `?favorites=` value: 1 is on, 0 is off, anything else leaves the stored choice. */
export function parseFavorites(param: string | null | undefined): boolean | undefined {
  return param === '1' ? true : param === '0' ? false : undefined;
}

/** Whether a model has a commitment: the count its row has; a model that can't be read has none. */
export const hasCommitments = (r: Row): boolean => !r.status.error && r.status.commitments > 0;

/**
 * The Team filter's options: My teams with teams of your own, All, No owner while a model has none (and while it is
 * the current choice, so the filter doesn't change by itself), then the teams.
 */
export function teamOptions(
  rows: Row[],
  myTeamIds: string[],
  teams: Array<{ id: string; name: string }>,
  current: string
): Array<{ value: string; label: string }> {
  return teamOptionsOf(
    rows.some((r) => !r.owner),
    myTeamIds,
    teams,
    current
  );
}

/** teamOptions for a list that has (or has not) a model without an owner: what the options depend on. */
export function teamOptionsOf(
  unowned: boolean,
  myTeamIds: string[],
  teams: Array<{ id: string; name: string }>,
  current: string
): Array<{ value: string; label: string }> {
  return [
    ...(myTeamIds.length ? [{ value: MINE, label: 'My teams' }] : []),
    { value: ALL, label: 'All' },
    ...(current === NONE || unowned ? [{ value: NONE, label: 'No owner' }] : []),
    ...teams.map((t) => ({ value: t.id, label: t.name })),
  ];
}
