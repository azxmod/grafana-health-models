import { countFor } from './TeamRows';

describe('countFor', () => {
  it('leaves out a model no source lists any more', () => {
    const gone = '2026-11-01T00:00:00Z';
    const models = {
      a: { owner: '7' },
      gone: { owner: '7', missingSince: gone },
      b: { subscriptions: { '7': { kind: 'assigned' as const, entities: ['x'] } } },
      goneToo: { subscriptions: { '7': { kind: 'following' as const, entities: [], all: true } }, missingSince: gone },
    };
    const c = countFor('7', models);
    expect(c.owned).toEqual(['a']);
    expect(c.subscribed).toEqual(['b']);
  });
});
