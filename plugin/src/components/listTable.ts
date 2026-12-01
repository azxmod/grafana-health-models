import { GrafanaTheme2 } from '@grafana/data';

// One table look for every list of the plugin (the models, alerts, maintenance windows, diagnostics, teams, the model
// drawer's Commitments): the header row, the rows, the separators, the state bar and the empty line come from here, and
// each list adds its own columns (gridTemplateColumns) and cells. A list on a page sits in a panel without padding, so
// header and rows share one cell padding (--table-x); inside a Section box (FlushTable) the padding is none, so the first
// column starts where the box's title does and the separators are as wide as the header's line.

/**
 * The side padding of the header and the rows, a CSS variable so a Section box can set it to none (FlushTable); the
 * default is 16 px; the state bar stands 2 px from the edge, 10 px before the text.
 */
const padX = (theme: GrafanaTheme2) => `var(--table-x, ${theme.spacing(2)})`;

/** The list's ul: no margin, no inset. */
export const tableList = () => ({ margin: 0, padding: 0, listStyle: 'none' as const });

/** A row's or the header's grid: columns of the list's own template, cells vertically centered. */
export const tableGrid = (theme: GrafanaTheme2) => ({
  display: 'grid',
  alignItems: 'center',
  columnGap: theme.spacing(2),
  minHeight: 44,
  padding: `${theme.spacing(0.5)} ${padX(theme)}`,
  '& > *': { minWidth: 0 },
});

/** A row: a weak line under it, none under the last, a hover background. */
export const tableRow = (theme: GrafanaTheme2) => ({
  position: 'relative' as const,
  borderBottom: `1px solid ${theme.colors.border.weak}`,
  '&:last-of-type': { borderBottom: 'none' },
  '&:hover': { background: theme.colors.action.hover },
});

/** The header row: the rows' grid, lower, with a weak line under it; the list adds its columns. */
export const tableHeader = (theme: GrafanaTheme2) => ({
  ...tableGrid(theme),
  minHeight: 32,
  paddingTop: 0,
  paddingBottom: 0,
  borderBottom: `1px solid ${theme.colors.border.weak}`,
});

/** A column name: small grey text. */
export const tableHead = (theme: GrafanaTheme2) => ({
  fontSize: theme.typography.bodySmall.fontSize,
  lineHeight: theme.typography.bodySmall.lineHeight,
  fontWeight: theme.typography.fontWeightRegular,
  color: theme.colors.text.secondary,
});

/** The state bar at a row's start, in the padding at the left of the text. */
export const tableStateBar = (theme: GrafanaTheme2) => ({
  position: 'absolute' as const,
  left: `var(--table-bar, ${theme.spacing(0.25)})`,
  top: 8,
  bottom: 8,
  width: 4,
  borderRadius: 2,
});

/** The one line of a list with nothing in it, in the rows' padding; no header above it. */
export const tableEmpty = (theme: GrafanaTheme2) => ({
  display: 'flex',
  alignItems: 'center',
  minHeight: 44,
  padding: `${theme.spacing(0.5)} ${padX(theme)}`,
});

// Sorting, the same on every list: click a column name to sort by it, again to reverse, a third time to go back to the
// list's own order; an arrow marks the active column. The sort is `?sort=<column>` (`-<column>` descending) on a page's
// list, local state in a drawer (SortHead, useSort); a list's own order, which stays without one, is what its page
// computes.

/** A sort: the column's key and whether it runs downward. */
export interface Sort {
  key: string;
  desc: boolean;
}

/** The sort an address value names (`name`, `-name`), or none for an empty value or a column the list doesn't have. */
export function parseSort(value: string | null | undefined, keys: readonly string[]): Sort | undefined {
  const desc = !!value?.startsWith('-');
  const key = desc ? value!.slice(1) : (value ?? '');
  return key && keys.includes(key) ? { key, desc } : undefined;
}

/** The address value of a sort: `name`, `-name`, none for no sort. */
export const sortValue = (s?: Sort): string | undefined => (s ? (s.desc ? `-${s.key}` : s.key) : undefined);

/** What a click on a column name does: sort by it, reverse it, then back to no sort. */
export function nextSort(current: Sort | undefined, key: string): Sort | undefined {
  if (current?.key !== key) {
    return { key, desc: false };
  }
  return current.desc ? undefined : { key, desc: true };
}

/** What a column's cell sorts by: a number, a text, or nothing (an empty cell goes last in either direction). */
export type SortValue = string | number | null | undefined;

/**
 * The rows in the sort's order: the column's value up (or down), an empty one last, rows with the same value in the order
 * they came in. Without a sort, or for a column `by` doesn't know, the rows as they are.
 */
export function sortRows<T>(rows: T[], sort: Sort | undefined, by: Record<string, (row: T) => SortValue>): T[] {
  const value = sort && by[sort.key];
  if (!sort || !value) {
    return rows;
  }
  const empty = (v: SortValue) => v === null || v === undefined || v === '' || Number.isNaN(v);
  return [...rows].sort((a, b) => {
    const [x, y] = [value(a), value(b)];
    if (empty(x) || empty(y)) {
      return empty(x) === empty(y) ? 0 : empty(x) ? 1 : -1;
    }
    const d =
      typeof x === 'number' && typeof y === 'number'
        ? x - y
        : String(x).localeCompare(String(y), undefined, { numeric: true, sensitivity: 'base' });
    return sort.desc ? -d : d;
  });
}

/** A sortable column name: the header's small grey text as a button, its arrow shown while it is the sort. */
export const tableSortButton = (theme: GrafanaTheme2) => ({
  display: 'inline-flex',
  alignItems: 'center',
  gap: theme.spacing(0.5),
  padding: 0,
  border: 0,
  background: 'none',
  font: 'inherit',
  color: 'inherit',
  cursor: 'pointer',
  '&:hover, &[aria-pressed="true"]': { color: theme.colors.text.primary },
});
