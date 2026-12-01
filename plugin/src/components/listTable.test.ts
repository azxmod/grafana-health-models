import { createTheme } from '@grafana/data';

import {
  nextSort,
  parseSort,
  sortRows,
  sortValue,
  tableEmpty,
  tableGrid,
  tableHeader,
  tableRow,
  tableStateBar,
} from './listTable';

const theme = createTheme();

describe('listTable', () => {
  it('gives the header, the rows and the empty line one side padding, a variable a Section box sets to none', () => {
    expect(tableGrid(theme).padding).toContain('var(--table-x');
    expect(tableHeader(theme).padding).toBe(tableGrid(theme).padding);
    expect(tableEmpty(theme).padding).toBe(tableGrid(theme).padding);
  });

  it('makes the header lower than a row, with a line under it, and no line under the last row', () => {
    expect(tableHeader(theme).minHeight).toBeLessThan(tableGrid(theme).minHeight);
    expect(tableHeader(theme).borderBottom).toContain('1px solid');
    expect(tableRow(theme)['&:last-of-type'].borderBottom).toBe('none');
  });

  it('puts the state bar at a variable offset', () => {
    expect(tableStateBar(theme).left).toContain('var(--table-bar');
  });
});

describe('sorting', () => {
  const keys = ['name', 'state'] as const;

  it('reads the address value, `-` for downward, and ignores a column the list does not have', () => {
    expect(parseSort('name', keys)).toEqual({ key: 'name', desc: false });
    expect(parseSort('-state', keys)).toEqual({ key: 'state', desc: true });
    expect(parseSort('nope', keys)).toBeUndefined();
    expect(parseSort('', keys)).toBeUndefined();
    expect(parseSort(null, keys)).toBeUndefined();
    expect(sortValue({ key: 'state', desc: true })).toBe('-state');
    expect(sortValue({ key: 'name', desc: false })).toBe('name');
    expect(sortValue(undefined)).toBeUndefined();
  });

  it('sorts on a click, reverses on the next, and goes back to the list order on the third', () => {
    const up = nextSort(undefined, 'name');
    expect(up).toEqual({ key: 'name', desc: false });
    const down = nextSort(up, 'name');
    expect(down).toEqual({ key: 'name', desc: true });
    expect(nextSort(down, 'name')).toBeUndefined();
    expect(nextSort(down, 'state')).toEqual({ key: 'state', desc: false });
  });

  const rows = [
    { n: 'b10', v: 2 },
    { n: 'a', v: undefined },
    { n: 'b2', v: 5 },
    { n: 'c', v: 2 },
  ];
  const by = { n: (r: (typeof rows)[0]) => r.n, v: (r: (typeof rows)[0]) => r.v };

  it('orders by the column, numbers in a text by value, an empty cell last either way, ties in the list order', () => {
    expect(sortRows(rows, { key: 'n', desc: false }, by).map((r) => r.n)).toEqual(['a', 'b2', 'b10', 'c']);
    expect(sortRows(rows, { key: 'n', desc: true }, by).map((r) => r.n)).toEqual(['c', 'b10', 'b2', 'a']);
    expect(sortRows(rows, { key: 'v', desc: false }, by).map((r) => r.n)).toEqual(['b10', 'c', 'b2', 'a']);
    expect(sortRows(rows, { key: 'v', desc: true }, by).map((r) => r.n)).toEqual(['b2', 'b10', 'c', 'a']);
  });

  it('leaves the rows alone without a sort or for a column it cannot sort', () => {
    expect(sortRows(rows, undefined, by)).toBe(rows);
    expect(sortRows(rows, { key: 'other', desc: false }, by)).toBe(rows);
  });
});
