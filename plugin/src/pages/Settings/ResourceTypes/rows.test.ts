import type { Catalog } from '../../../resourceTypes';
import {
  addRow,
  deleteRow,
  edit,
  isDirty,
  markOf,
  matching,
  revert,
  rowProblems,
  setHidden,
  toEditRows,
  toSave,
} from './rows';

const shipped = [
  { type: 'Microsoft.Web/sites', name: 'App Service', icon: 'cloud' },
  { type: 'Microsoft.Cache/redis', name: 'Redis cache', icon: 'bolt' },
  { type: 'Microsoft.Sql/servers', name: 'SQL server', icon: 'database' },
];
const azure: Catalog = {
  name: 'azure',
  rev: 0,
  shipped,
  changes: [],
  effective: [
    { type: 'Microsoft.Web/sites', name: 'Web app', icon: 'cloud' }, // edited
    { type: 'Microsoft.Cache/redis', hidden: true }, // hidden
    shipped[2], // as shipped
    { type: 'Datadog.Observability/monitors', name: 'Monitor', icon: 'chart-line' }, // added
  ],
};

describe('the rows of a catalog', () => {
  const rows = toEditRows(azure);

  it('are marked against the shipped rows', () => {
    expect(rows.map((r) => r.state)).toEqual(['edited', 'hidden', 'shipped', 'added']);
    expect(rows[1]).toMatchObject({ name: 'Redis cache', icon: 'bolt' }); // a hidden row shows the shipped name
  });

  it('give each mark its action', () => {
    expect(rows.map((r) => markOf(r, 'azure'))).toEqual([
      { label: 'edited', action: 'Revert' },
      { label: 'hidden', action: 'Unhide' },
      { label: '', action: '' },
      { label: 'added', action: 'Delete' },
    ]);
    expect(markOf(rows[3], 'custom')).toEqual({ label: '', action: 'Delete' });
  });

  it('change state as they are edited, reverted, hidden and unhidden', () => {
    let r = edit(rows, 2, { name: 'SQL' });
    expect(r[2].state).toBe('edited');
    expect(edit(r, 2, { name: 'SQL server' })[2].state).toBe('shipped'); // typed back to the shipped name
    r = revert(rows, 0);
    expect(r[0]).toMatchObject({ state: 'shipped', name: 'App Service' });
    r = setHidden(rows, 2, true);
    expect(r[2].state).toBe('hidden');
    expect(setHidden(r, 2, false)[2].state).toBe('shipped');
    expect(setHidden(rows, 0, true).map((x) => x.state)[0]).toBe('hidden');
    expect(setHidden(setHidden(rows, 0, true), 0, false)[0].state).toBe('edited'); // the edit survives
    expect(setHidden(rows, 3, true)[3].state).toBe('added'); // an added row has nothing to hide
  });

  it('are saved as the effective rows, a hidden one by its type only', () => {
    expect(toSave(rows)).toEqual([
      { type: 'Microsoft.Web/sites', name: 'Web app', icon: 'cloud' },
      { type: 'Microsoft.Cache/redis', hidden: true },
      { type: 'Microsoft.Sql/servers', name: 'SQL server', icon: 'database' },
      { type: 'Datadog.Observability/monitors', name: 'Monitor', icon: 'chart-line' },
    ]);
    expect(isDirty(rows, rows)).toBe(false);
    expect(isDirty(edit(rows, 0, { name: 'x' }), rows)).toBe(true);
  });

  it('add and delete', () => {
    const more = addRow(rows);
    expect(more).toHaveLength(5);
    expect(more[0]).toMatchObject({ type: '', state: 'added' });
    expect(deleteRow(more, 0)).toEqual(rows);
  });

  it('search the type and the name ignoring case', () => {
    expect(matching(rows, 'REDIS')).toEqual([1]);
    expect(matching(rows, 'microsoft.')).toEqual([0, 1, 2]);
    expect(matching(rows, ' ')).toEqual([0, 1, 2, 3]);
    expect(matching(rows, 'zzz')).toEqual([]);
  });
});

describe('rowProblems', () => {
  it('names what is wrong with a row, the other tab included', () => {
    let rows = toEditRows(azure);
    rows = [...rows, ...addRow(addRow(addRow(addRow([]))))];
    rows = edit(rows, 4, { type: 'AWS::S3::Bucket', name: 'Bucket' });
    rows = edit(rows, 5, { type: 'microsoft.web/SITES', name: 'Again' });
    rows = edit(rows, 6, { type: 'Microsoft.New/things', name: '' });
    expect(rowProblems(rows, 'azure')).toEqual([
      '',
      '',
      '',
      '',
      'an AWS type: edit it in the AWS catalog',
      'This type is listed twice',
      'A name to show',
      'A resource type, such as Microsoft.Web/sites',
    ]);
  });
  it('accepts anything with no provider shape on Custom, and refuses a provider type there', () => {
    let rows = edit(addRow(addRow([])), 0, { type: 'queue-worker', name: 'Worker' });
    rows = edit(rows, 1, { type: 'run.googleapis.com/Service', name: 'Run' });
    expect(rowProblems(rows, 'custom')).toEqual(['', 'a GCP type: edit it in the GCP catalog']);
  });
});
