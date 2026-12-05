import { entityTree, hasChildren, initialCollapsed, visibleRows } from './tree';

const nodes = [
  { id: 'root', label: 'Shop' },
  { id: 'checkout', label: 'Checkout' },
  { id: 'search', label: 'Product search' },
  { id: 'storage', label: 'Storage account' },
];

describe('entityTree', () => {
  it('indents children under their parents and repeats a shared entity under each parent', () => {
    const rows = entityTree(nodes, [
      { source: 'root', target: 'search' },
      { source: 'root', target: 'checkout' },
      { source: 'checkout', target: 'storage' },
      { source: 'search', target: 'storage' },
    ]);
    expect(rows.map((r) => `${r.depth}:${r.id}`)).toEqual([
      '0:root',
      '1:checkout',
      '2:storage',
      '1:search',
      '2:storage',
    ]);
    expect(new Set(rows.map((r) => r.key)).size).toBe(rows.length);
  });

  it('keeps entities in a cycle and ignores edges to unknown entities', () => {
    const rows = entityTree(nodes.slice(1, 3), [
      { source: 'checkout', target: 'search' },
      { source: 'search', target: 'checkout' },
      { source: 'checkout', target: 'gone' },
    ]);
    expect(rows.map((r) => r.id).sort()).toEqual(['checkout', 'search']);
  });
});

describe('collapsing', () => {
  const rows = entityTree(nodes, [
    { source: 'root', target: 'search' },
    { source: 'root', target: 'checkout' },
    { source: 'checkout', target: 'storage' },
    { source: 'search', target: 'storage' },
  ]);

  it('hides the rows under a collapsed parent', () => {
    expect(visibleRows(rows, new Set(['root/checkout'])).map((r) => r.key)).toEqual([
      'root',
      'root/checkout',
      'root/search',
      'root/search/storage',
    ]);
  });

  it('starts with the parents collapsed unless something chosen is under them', () => {
    expect([...initialCollapsed(rows, new Set())].sort()).toEqual(['root/checkout', 'root/search']);
    expect([...initialCollapsed(rows, new Set(['storage']))]).toEqual([]);
    expect(hasChildren(rows, 0)).toBe(true);
    expect(hasChildren(rows, 2)).toBe(false);
  });
});
