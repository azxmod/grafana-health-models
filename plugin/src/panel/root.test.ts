import { rootOf } from './root';

describe('rootOf', () => {
  it('is the own card nothing of the model points to, though the models above point at it', () => {
    const nodes = [
      { id: 'a|root', kind: 'own' },
      { id: 'child', kind: 'own' },
      { id: '~up|m|x', kind: 'parent' },
      { id: 'a|root|n', kind: 'nested' },
    ];
    const edges = [
      { source: 'a|root', target: 'child' },
      { source: '~up|m|x', target: 'a|root' },
      { source: 'child', target: 'a|root|n' },
    ];
    expect(rootOf(nodes, edges)).toBe('a|root');
    // a card of a model above as the first card does not make it the root
    expect(rootOf([nodes[2], ...nodes.slice(0, 2)], edges)).toBe('a|root');
  });

  it('is only the first of two own cards nothing points to', () => {
    const nodes = [
      { id: 'a', kind: 'own' },
      { id: 'b', kind: 'own' },
    ];
    expect(rootOf(nodes, [])).toBe('a');
    expect(rootOf([...nodes].reverse(), [])).toBe('b');
  });

  it('is none for a graph without an own card', () => {
    expect(rootOf([{ id: '~up|m|x', kind: 'parent' }], [])).toBeUndefined();
  });
});
