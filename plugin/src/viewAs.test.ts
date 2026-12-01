import { defaultModelsFor, ViewAsReads, viewAsOptions, VIEW_MINE } from './viewAs';

const teams = { '1': { defaultModels: ['custom/a'] }, '2': { defaultModels: ['custom/b', 'custom/a'] } };
const mine = [
  { id: '1', name: 'Alpha' },
  { id: '2', name: 'Beta' },
];

describe('View as', () => {
  it('lists My teams first, then the teams; the last choice goes first', () => {
    expect(viewAsOptions(mine).map((o) => o.text)).toEqual(['My teams', 'Alpha', 'Beta']);
    expect(viewAsOptions(mine, '2').map((o) => o.value)).toEqual(['2', VIEW_MINE, '1']);
    expect(viewAsOptions(mine, 'gone').map((o) => o.value)).toEqual([VIEW_MINE, '1', '2']);
  });

  it("puts the merged default models of the viewer's teams first for My teams, one team's own list for a team", () => {
    expect(defaultModelsFor(VIEW_MINE, teams, mine)).toEqual(['custom/a', 'custom/b']);
    expect(defaultModelsFor('2', teams, mine)).toEqual(['custom/b', 'custom/a']);
    expect(defaultModelsFor('9', teams, mine)).toEqual([]);
  });
});

describe('ViewAsReads', () => {
  it('the value a dashboard opens with is not a choice; a later different one is, once', () => {
    const r = new ViewAsReads();
    r.opened();
    expect(r.changed('2')).toBe(false); // the address or the stored choice
    expect(r.changed('2')).toBe(false); // the list asked again
    expect(r.changed(VIEW_MINE)).toBe(true); // the viewer picked
    expect(r.changed(VIEW_MINE)).toBe(false);
  });

  it('a second dashboard load in the same page starts again: its address is not a choice', () => {
    const r = new ViewAsReads();
    r.opened();
    r.changed(VIEW_MINE);
    r.opened();
    expect(r.changed('3')).toBe(false);
    expect(r.changed('1')).toBe(true);
  });

  it('a new instance (a reload) treats its first read as the opening one, whatever is stored', () => {
    expect(new ViewAsReads().changed('2')).toBe(false);
  });

  it('an unresolved variable is nothing', () => {
    const r = new ViewAsReads();
    r.opened();
    expect(r.changed('$viewAs')).toBe(false);
    expect(r.changed('')).toBe(false);
    expect(r.changed('2')).toBe(false);
  });
});
