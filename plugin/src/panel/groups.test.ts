import { groupIndex, groupName, LayoutGroup } from './groups';

const own: LayoutGroup = { key: '', kind: 'own', members: ['root', 'e1'], depth: 0 };
const web: LayoutGroup = { key: 'e1', kind: 'nested', openers: ['e1'], members: ['n1', 'n2'], depth: 1 };
const db: LayoutGroup = { key: 'n1', kind: 'nested', openers: ['n1'], members: ['n2'], parent: 'e1', depth: 2 };
const above: LayoutGroup = { key: 'up1', kind: 'parent', members: ['p1'], depth: 2 };

describe('groupIndex', () => {
  it('puts each card in its innermost group', () => {
    const index = groupIndex(
      [own, web, db, above],
      [
        { id: 'root', kind: 'own' },
        { id: 'n1', kind: 'nested', parentKey: 'e1' },
        { id: 'n2', kind: 'nested', parentKey: 'n1' },
        { id: 'p1', kind: 'parent', parentKey: 'up1' },
      ]
    );
    expect(index.get('root')).toBe(own);
    expect(index.get('n1')).toBe(web);
    expect(index.get('n2')).toBe(db);
    expect(index.get('p1')).toBe(above);
    expect(index.get('nobody')).toBeUndefined();
  });

  it('takes the group the card names, not the deepest: two groups of one depth hold a nested card of a model above', () => {
    // p1 is a card of a model above (group up1, depth 2); q opens below it, in the nested group p1 (depth 2 as well)
    const up: LayoutGroup = { key: 'up1', kind: 'parent', members: ['p1', 'q'], depth: 2 };
    const below: LayoutGroup = { key: 'p1', kind: 'nested', openers: ['p1'], members: ['q'], parent: 'up1', depth: 2 };
    const index = groupIndex(
      [up, below],
      [
        { id: 'p1', kind: 'parent', parentKey: 'up1' },
        { id: 'q', kind: 'nested', parentKey: 'p1' },
      ]
    );
    expect(index.get('q')).toBe(below);
    expect(index.get('p1')).toBe(up);
  });
});

describe('groupName', () => {
  const cards = new Map([
    ['e1', { id: 'e1', title: 'Website' }],
    ['n1', { id: 'n1', title: 'N1', parentKey: 'e1', model: 'storefront' }],
    ['n2', { id: 'n2', title: 'N2', parentKey: 'n1' }],
    ['p1', { id: 'p1', title: 'P1', parentKey: 'up1', model: 'portal' }],
  ]);

  it("is the own group's name for the model's own and the cards' model for the others", () => {
    expect(groupName(own, 'stock-lookup', cards)).toBe('stock-lookup');
    expect(groupName(own, undefined, cards)).toBe('');
    expect(groupName(web, undefined, cards)).toBe('storefront');
    expect(groupName(above, undefined, cards)).toBe('portal');
  });

  it('falls back to the title of the entity that opened the group', () => {
    expect(groupName(db, undefined, cards)).toBe('N1');
    expect(groupName({ ...web, members: ['n2'] }, undefined, cards)).toBe('Website');
    expect(groupName({ ...above, members: [] }, undefined, cards)).toBe('');
  });
});
