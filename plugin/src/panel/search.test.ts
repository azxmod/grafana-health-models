import { findCards } from './search';
import type { GraphNode } from './types';

const node = (id: string, title: string, o: Partial<GraphNode> = {}) =>
  ({ id, title, name: id, state: 'Healthy', kind: 'own', ...o }) as GraphNode;

const nodes = [
  node('web', 'Website'),
  node('db', 'Catalog database', { resourceType: 'SQL server' }),
  node('mail', 'Mail queue'),
  node('catalog/lookups', 'Lookups', { kind: 'nested', model: 'catalog-services' }),
  node('catalog/more', 'Catalog API', { kind: 'nested', model: 'catalog-services', name: undefined }),
  node('up', 'Website upstream', { kind: 'parent' }),
];

describe('findCards', () => {
  it('finds a card by part of its title, whatever the case', () => {
    expect(findCards(nodes, 'WEB').map((m) => m.node.id)).toEqual(['web']);
    expect(findCards(nodes, 'base').map((m) => m.node.id)).toEqual(['db']);
  });

  it('takes every word anywhere in the title, resource type or model', () => {
    expect(findCards(nodes, 'database catalog').map((m) => m.node.id)).toEqual(['db']);
    expect(findCards(nodes, 'sql').map((m) => m.node.id)).toEqual(['db']);
  });

  it('names the model of a nested entity, and finds it by the model name', () => {
    const [m] = findCards(nodes, 'catalog-services');
    expect(m.node.id).toBe('catalog/lookups');
    expect(m.model).toBe('catalog-services');
    expect(findCards(nodes, 'web')[0].model).toBe('');
  });

  it('puts titles that start with the text first, and leaves out models above and "+N more" cards', () => {
    expect(findCards(nodes, 'catalog').map((m) => m.node.id)).toEqual(['db', 'catalog/lookups']);
    expect(findCards(nodes, 'upstream')).toEqual([]);
  });

  it('finds nothing for nothing typed', () => {
    expect(findCards(nodes, '  ')).toEqual([]);
  });
});
