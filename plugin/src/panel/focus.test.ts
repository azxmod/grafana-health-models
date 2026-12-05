import { descendants, failingPath, focusSet, homeNodes } from './focus';

// root → a → a1, root → b → b1; a and b share the child shared
const nodes = ['root', 'a', 'b', 'a1', 'b1', 'shared'];
const edges = [
  { source: 'root', target: 'a' },
  { source: 'root', target: 'b' },
  { source: 'a', target: 'a1' },
  { source: 'b', target: 'b1' },
  { source: 'a', target: 'shared' },
  { source: 'b', target: 'shared' },
];

describe('focusSet', () => {
  it('keeps the entity, what it depends on and the path to the root', () => {
    expect([...focusSet('a', nodes, edges)].sort()).toEqual(['a', 'a1', 'root', 'shared']);
  });

  it('follows peer edges down but not up', () => {
    const peers = [...edges, { source: 'b', target: 'a', peer: true }];
    expect(focusSet('a', nodes, peers).has('b')).toBe(false);
    expect(focusSet('b', nodes, peers).has('a')).toBe(true);
  });

  it('is empty without a focus or for an unknown entity', () => {
    expect(focusSet('', nodes, edges).size).toBe(0);
    expect(focusSet('missing', nodes, edges).size).toBe(0);
  });
});

describe('homeNodes', () => {
  const nodes = [{ id: 'a' }, { id: 'b' }];
  const focused = new Set(['a']);
  it('fits the focused part in a panel', () => {
    expect(homeNodes(nodes, focused, {})).toEqual([{ id: 'a' }]);
  });
  it('fits the whole graph without focus zoom', () => {
    expect(homeNodes(nodes, focused, { focusZoom: false })).toEqual([]);
  });
});

describe('failingPath', () => {
  const states = (bad: string[]) => nodes.map((id) => ({ id, state: bad.includes(id) ? 'Unhealthy' : 'Healthy' }));
  it('is the failing entities and their way up to the root', () => {
    expect([...failingPath(states(['a1']), edges)].sort()).toEqual(['a', 'a1', 'root']);
    expect([...failingPath(states(['shared']), edges)].sort()).toEqual(['a', 'b', 'root', 'shared']);
  });
  it('is empty when nothing fails', () => {
    expect(failingPath(states([]), edges).size).toBe(0);
  });
});

describe('descendants', () => {
  it('is the entity and everything below it', () => {
    expect([...descendants('a', edges)].sort()).toEqual(['a', 'a1', 'shared']);
    expect([...descendants('root', edges)].sort()).toEqual([...nodes].sort());
    expect([...descendants('shared', edges)]).toEqual(['shared']);
  });
});
