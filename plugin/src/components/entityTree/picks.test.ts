import { entityTree } from './tree';
import { coveredBy, descendantsOf, filterRows, pick, topmost } from './picks';

// shop > checkout > (orders > (queue, storage), payments), shop > search > catalog > storage; web is under checkout and search
const nodes = ['shop', 'checkout', 'orders', 'queue', 'storage', 'payments', 'search', 'catalog', 'web'].map((id) => ({
  id,
  label: id,
}));
const edges = [
  ['shop', 'checkout'],
  ['checkout', 'orders'],
  ['orders', 'queue'],
  ['orders', 'storage'],
  ['checkout', 'payments'],
  ['checkout', 'web'],
  ['shop', 'search'],
  ['search', 'catalog'],
  ['catalog', 'storage'],
  ['search', 'web'],
].map(([source, target]) => ({ source, target }));
const rows = entityTree(nodes, edges);

describe('the tree of the picker', () => {
  it('lists an entity under each of its parents, and all its descendants', () => {
    expect(descendantsOf(rows, 'checkout')).toEqual(new Set(['orders', 'queue', 'storage', 'payments', 'web']));
    expect(descendantsOf(rows, 'catalog')).toEqual(new Set(['storage']));
    expect(descendantsOf(rows, 'queue')).toEqual(new Set());
  });

  it('covers what is below a pick, and a shared entity wherever one of its parents is picked', () => {
    expect(coveredBy(rows, ['orders'])).toEqual(new Set(['queue', 'storage']));
    // storage is under orders and under catalog: picking catalog covers it too
    expect(coveredBy(rows, ['catalog'])).toEqual(new Set(['storage']));
    expect(coveredBy(rows, ['payments'])).toEqual(new Set());
  });

  it('folds the picks below a new pick into it, and keeps the others', () => {
    expect(pick(rows, ['queue', 'payments'], 'checkout')).toEqual(['checkout']);
    expect(pick(rows, ['catalog'], 'orders')).toEqual(['catalog', 'orders']);
    expect(pick(rows, [], 'web')).toEqual(['web']);
  });

  it('shows only the topmost picks', () => {
    expect(topmost(rows, ['checkout', 'queue', 'catalog'])).toEqual(['checkout', 'catalog']);
  });

  it('keeps the ancestors of what a search matches', () => {
    const keys = filterRows(rows, 'queue').map((r) => r.key);
    expect(keys).toEqual(['shop', 'shop/checkout', 'shop/checkout/orders', 'shop/checkout/orders/queue']);
    expect(filterRows(rows, '')).toHaveLength(rows.length);
    expect(filterRows(rows, 'nothing')).toEqual([]);
  });
});
