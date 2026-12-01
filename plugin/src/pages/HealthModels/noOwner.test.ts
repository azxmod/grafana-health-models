import type { Row } from '../Models/row';
import { ALL, filterRows, NONE, teamOptions, validTeamFilter } from './filter';

const row = (name: string, o: Partial<Row> = {}): Row =>
  ({
    status: { name, id: `/${name}`, type: 'Custom', state: 'Healthy', error: '' },
    dsUid: 'ds1',
    tenant: 'T',
    subscribed: [],
    following: [],
    teamIds: [],
    ...o,
  }) as Row;

describe('the No owner team filter', () => {
  const rows = [row('a', { owner: { id: '1', name: 'A' }, teamIds: ['1'] }), row('b', { teamIds: ['2'] }), row('c')];

  it('keeps the models without an owner, even those a team subscribes to', () => {
    expect(filterRows(rows, { team: NONE }, ['1']).map((r) => r.status.name)).toEqual(['b', 'c']);
  });

  it('is a valid stored choice, for anyone', () => {
    expect(validTeamFilter(NONE, [], [], ALL)).toBe(NONE);
  });

  it('is an option while a model has no owner, or while it is the current choice', () => {
    const labels = (rs: Row[], current: string) =>
      teamOptions(rs, [], [{ id: '1', name: 'A' }], current).map((o) => o.label);
    expect(labels(rows, ALL)).toEqual(['All', 'No owner', 'A']);
    const owned = [rows[0]];
    expect(labels(owned, ALL)).toEqual(['All', 'A']);
    expect(labels(owned, NONE)).toEqual(['All', 'No owner', 'A']);
  });

  it('puts My teams first for people with a team', () => {
    expect(teamOptions([], ['1'], [], ALL).map((o) => o.label)).toEqual(['My teams', 'All']);
  });
});
