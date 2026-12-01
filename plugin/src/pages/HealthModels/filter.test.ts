import type { Row } from '../Models/row';
import { ALL, defaultTeamFilter, filterRows, matchesSearch, MINE, searchText, validTeamFilter } from './filter';

const row = (name: string, o: Partial<Row> & { state?: string; type?: string } = {}): Row =>
  ({
    status: { name, id: `/${name}`, type: o.type ?? 'Azure Monitor', state: o.state ?? 'Healthy', error: '' },
    dsUid: 'ds1',
    tenant: 'T',
    subscribed: [],
    following: [],
    teamIds: [],
    silent: false,
    favorite: false,
    onFavorite: () => undefined,
    isDefault: false,
    onDefault: () => undefined,
    ...o,
  }) as Row;

const rows = [
  row('shop', { teamIds: ['1', '2'] }),
  row('pay', { teamIds: ['3'], state: 'Unhealthy' }),
  row('orph', { dsUid: 'ds2', tenant: 'aws-prod', type: 'Custom' }),
];
const names = (rs: Row[]) => rs.map((r) => r.status.name);

describe('filterRows', () => {
  it('My teams keeps the models the viewer teams own, act on or follow', () => {
    expect(names(filterRows(rows, { team: MINE }, ['2']))).toEqual(['shop']);
    expect(names(filterRows(rows, { team: MINE }, []))).toEqual([]);
  });
  it('All keeps every model, a team its own', () => {
    expect(names(filterRows(rows, { team: ALL }, ['2']))).toEqual(['shop', 'pay', 'orph']);
    expect(names(filterRows(rows, { team: '3' }, ['2']))).toEqual(['pay']);
  });
  it('Tenant (by key, not by datasource), type and state narrow it', () => {
    expect(names(filterRows(rows, { team: ALL, tenant: 'aws-prod' }, []))).toEqual(['orph']);
    expect(names(filterRows(rows, { team: ALL, type: 'Custom' }, []))).toEqual(['orph']);
    expect(names(filterRows(rows, { team: ALL, state: 'Unhealthy' }, []))).toEqual(['pay']);
  });
});

describe('search', () => {
  it('narrows the models by name, whatever the case, with the other filters', () => {
    expect(names(filterRows(rows, { team: ALL, q: 'SHO' }, []))).toEqual(['shop']);
    expect(names(filterRows(rows, { team: ALL, q: 'o', state: 'Unhealthy' }, []))).toEqual([]);
    expect(names(filterRows(rows, { team: ALL, q: ' ' }, []))).toEqual(['shop', 'pay', 'orph']);
  });
  it('matches any of the texts, and an incident number is no name', () => {
    expect(matchesSearch('web', 'Shop', 'Web tier')).toBe(true);
    expect(matchesSearch('api', 'Shop', undefined)).toBe(false);
    expect(searchText('#123')).toBe('');
    expect(searchText('123')).toBe('123');
    expect(names(filterRows(rows, { team: ALL, q: '#12' }, []))).toHaveLength(3);
  });
});

describe('team filter defaults', () => {
  it('is All for Admins and people in no team, else My teams', () => {
    expect(defaultTeamFilter(true, ['1'])).toBe(ALL);
    expect(defaultTeamFilter(true, [])).toBe(ALL);
    expect(defaultTeamFilter(false, [])).toBe(ALL);
    expect(defaultTeamFilter(false, ['1'])).toBe(MINE);
  });
  it('keeps a stored choice that is still valid', () => {
    expect(validTeamFilter('3', ['1', '3'], ['1'], MINE)).toBe('3');
    expect(validTeamFilter('9', ['1', '3'], ['1'], MINE)).toBe(MINE);
    expect(validTeamFilter(MINE, [], [], ALL)).toBe(ALL);
    expect(validTeamFilter(undefined, [], [], ALL)).toBe(ALL);
  });
});
