/**
 * The rows of one catalog as the Resource types page edits them (docs/contributing/design/resource-types.md, "Handling"): pure
 * functions, nothing saved until Save. A row is shipped, edited (differs from the shipped row), added (the shipped list
 * lacks it; on Custom every row is) or hidden (a shipped row you hide keeps its place, grayed).
 */
import { Catalog, CatalogName, catalogOf, tabHint, TypeRow } from '../../../resourceTypes';

export type RowState = 'shipped' | 'edited' | 'added' | 'hidden';

export interface EditRow {
  /** Identifies the row on the page while its type is edited. */
  id: string;
  type: string;
  name: string;
  icon: string;
  state: RowState;
  /** The shipped row this one sits on; none for an added row. */
  shipped?: TypeRow;
}

const key = (t: string) => t.trim().toLowerCase();

const same = (r: { name: string; icon: string }, s: TypeRow) =>
  r.name.trim() === (s.name ?? '') && r.icon === (s.icon ?? '');

/** The rows to edit: the effective ones, each marked against the shipped row. */
export function toEditRows(c: Catalog): EditRow[] {
  const shipped = new Map(c.shipped.map((s) => [key(s.type), s]));
  return c.effective.map((e) => {
    const s = shipped.get(key(e.type));
    if (e.hidden) {
      return {
        id: `t:${key(e.type)}`,
        type: e.type,
        name: s?.name ?? '',
        icon: s?.icon ?? '',
        state: 'hidden',
        shipped: s,
      };
    }
    const row = { id: `t:${key(e.type)}`, type: e.type, name: e.name ?? '', icon: e.icon ?? '', shipped: s };
    return { ...row, state: !s ? 'added' : same(row, s) ? 'shipped' : 'edited' };
  });
}

/** The state of a row with these values. */
function stateOf(r: Omit<EditRow, 'state'>): RowState {
  return !r.shipped ? 'added' : same(r, r.shipped) ? 'shipped' : 'edited';
}

/** Edits a row's name or icon. */
export function edit(rows: EditRow[], i: number, patch: Partial<Pick<EditRow, 'type' | 'name' | 'icon'>>): EditRow[] {
  return rows.map((r, j) => {
    if (j !== i) {
      return r;
    }
    const next = { ...r, ...patch };
    return { ...next, state: next.state === 'hidden' ? 'hidden' : stateOf(next) };
  });
}

/** Revert: the row is the shipped one again. */
export function revert(rows: EditRow[], i: number): EditRow[] {
  return rows.map((r, j) =>
    j === i && r.shipped
      ? { ...r, name: r.shipped.name ?? '', icon: r.shipped.icon ?? '', state: 'shipped' as const }
      : r
  );
}

/** Hide a shipped row; Unhide brings it back with whatever name and icon it had. */
export function setHidden(rows: EditRow[], i: number, hidden: boolean): EditRow[] {
  return rows.map((r, j) => (j === i && r.shipped ? { ...r, state: hidden ? 'hidden' : stateOf(r) } : r));
}

let added = 0;
/** A new row at the top of the list. */
export const addRow = (rows: EditRow[]): EditRow[] => [
  { id: `n:${++added}`, type: '', name: '', icon: '', state: 'added' },
  ...rows,
];

export const deleteRow = (rows: EditRow[], i: number): EditRow[] => rows.filter((_, j) => j !== i);

/** The rows PUT resource-types/<name> takes: a hidden row has its type only. */
export function toSave(rows: EditRow[]): TypeRow[] {
  return rows.map((r) =>
    r.state === 'hidden'
      ? { type: r.type.trim(), hidden: true }
      : { type: r.type.trim(), name: r.name.trim(), ...(r.icon ? { icon: r.icon } : {}) }
  );
}

/** Whether the rows differ from the ones read. */
export const isDirty = (rows: EditRow[], saved: EditRow[]): boolean =>
  JSON.stringify(toSave(rows)) !== JSON.stringify(toSave(saved));

/** Why each row can't be saved ("" when it can), aligned with rows. Types compare ignoring case. */
export function rowProblems(rows: EditRow[], tab: CatalogName): string[] {
  return rows.map((r, i) => {
    const t = key(r.type);
    switch (true) {
      case t === '':
        return 'A resource type, such as Microsoft.Web/sites';
      case catalogOf(t) !== tab:
        return tabHint(r.type);
      case rows.findIndex((o) => key(o.type) === t) !== i:
        return 'This type is listed twice';
      case r.state !== 'hidden' && r.name.trim() === '':
        return 'A name to show';
      default:
        return '';
    }
  });
}

/** The mark beside a row and its action ("edited · Revert"). */
export function markOf(r: EditRow, tab: CatalogName): { label: string; action: string } {
  if (tab === 'custom') {
    return { label: '', action: 'Delete' };
  }
  switch (r.state) {
    case 'edited':
      return { label: 'edited', action: 'Revert' };
    case 'added':
      return { label: 'added', action: 'Delete' };
    case 'hidden':
      return { label: 'hidden', action: 'Unhide' };
    default:
      return { label: '', action: '' };
  }
}

/** The indexes of the rows whose type or name contains the search, ignoring case; all without one. */
export function matching(rows: EditRow[], search: string): number[] {
  const q = search.trim().toLowerCase();
  return rows.flatMap((r, i) =>
    !q || r.type.toLowerCase().includes(q) || r.name.toLowerCase().includes(q) ? [i] : []
  );
}
