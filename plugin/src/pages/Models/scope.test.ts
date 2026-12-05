import type { Row } from './row';
import { usedByHint, usedByText, viewOf, viewRows } from './scope';

const row = (id: string, o: { favorite?: boolean } = {}) =>
  ({ status: { id, name: id, commitments: 0 }, favorite: !!o.favorite }) as unknown as Row;

describe('viewOf', () => {
  it('is Favorites for ?tab=favorites, else All', () => {
    expect(viewOf(null)).toBe('all');
    expect(viewOf('all')).toBe('all');
    expect(viewOf('favorites')).toBe('favorites');
    expect(viewOf('commitments')).toBe('all');
  });
});

describe('viewRows', () => {
  const rows = [row('a', { favorite: true }), row('b'), row('c')];
  it('All lists every model, Favorites the starred', () => {
    expect(viewRows(rows, 'all')).toHaveLength(3);
    expect(viewRows(rows, 'favorites').map((r) => r.status.id)).toEqual(['a']);
  });
});

describe('nested in', () => {
  it('never shows an ID: a model without a name shows the last part of its ID', () => {
    const m = { model: '/subscriptions/s/providers/x/healthmodels/shop', name: '', entities: ['e'] };
    expect(usedByHint([m])).toBe('shop');
  });

  it('says nothing for a main model and the count for the others', () => {
    expect(usedByText(0)).toBe('');
    expect(usedByText(undefined)).toBe('');
    expect(usedByText(1)).toBe('nested in 1');
    expect(usedByText(5)).toBe('nested in 5');
  });
  it('names the referencing models, eight at most', () => {
    const m = (n: number) => ({ model: `custom/m${n}`, name: `m${n}`, entities: ['x'] });
    expect(usedByHint([m(1), m(2)])).toBe('m1, m2');
    const ten = Array.from({ length: 10 }, (_, i) => m(i + 1));
    expect(usedByHint(ten)).toBe('m1, m2, m3, m4, m5, m6, m7, m8 +2 more');
    expect(usedByHint(undefined)).toBe('');
  });
});
