import { toDataFrame } from '@grafana/data';

import { ofAnotherModel, parseFrames } from './data';

describe('parseFrames', () => {
  test('takes the first signal error of an entity, none for an empty one', () => {
    const nodes = toDataFrame({
      name: 'nodes',
      fields: [
        { name: 'id', values: ['a', 'b'] },
        { name: 'signalError', values: ['Metrics query failed', ''] },
      ],
    });
    const { nodes: parsed } = parseFrames([nodes]);
    expect(parsed[0].signalError).toBe('Metrics query failed');
    expect(parsed[1].signalError).toBeUndefined();
  });

  test('takes the nested model an entity of an expanded graph belongs to', () => {
    const nodes = toDataFrame({
      name: 'nodes',
      fields: [
        { name: 'id', values: ['checkout', 'checkout|gateway'] },
        { name: 'model', values: ['', 'checkout'] },
        { name: 'modelId', values: ['', 'opaque/checkout'] },
      ],
    });
    const { nodes: parsed } = parseFrames([nodes]);
    expect(parsed[0]).toMatchObject({ model: undefined, modelId: undefined });
    expect(parsed[1]).toMatchObject({ model: 'checkout', modelId: 'opaque/checkout' });
  });

  test("takes a nested model's name from the frame, not from its ID", () => {
    const nodes = toDataFrame({
      name: 'nodes',
      fields: [
        { name: 'id', values: ['checkout', 'payments'] },
        { name: 'state', values: ['Healthy', 'Degraded'] },
        { name: 'nestedModel', values: ['', 'opaque/id/of/a-model'] },
        { name: 'nestedModelName', values: ['', 'Payments'] },
        { name: 'nestedEntity', values: ['', ''] },
      ],
    });
    const edges = toDataFrame({
      name: 'edges',
      fields: [
        { name: 'source', values: ['checkout'] },
        { name: 'target', values: ['payments'] },
      ],
    });
    const { nodes: parsed, edges: parsedEdges } = parseFrames([nodes, edges]);
    expect(parsed[0]).toMatchObject({ id: 'checkout', nestedModel: undefined, nestedModelName: undefined });
    expect(parsed[1]).toMatchObject({
      id: 'payments',
      state: 'Degraded',
      nestedModel: 'opaque/id/of/a-model',
      nestedModelName: 'Payments',
    });
    expect(parsedEdges).toEqual([{ source: 'checkout', target: 'payments' }]);
  });

  test('names the closed cards that nest the same model on the full copy, and the full copy on each of them', () => {
    const nodes = toDataFrame({
      name: 'nodes',
      fields: [
        { name: 'id', values: ['live', 'chat', 'site'] },
        { name: 'title', values: ['Live departures', 'Chat', 'Site'] },
        { name: 'sharedWith', values: ['', 'live', 'live'] },
        { name: 'sharedBy', values: ['chat\nsite', '', ''] },
      ],
    });
    const { nodes: parsed } = parseFrames([nodes]);
    expect(parsed[0]).toMatchObject({ sharedBy: ['Chat', 'Site'], sharedWith: undefined });
    expect(parsed[1]).toMatchObject({ sharedBy: undefined, sharedWith: 'live', sharedWithTitle: 'Live departures' });
  });

  test('reads the resource type and its catalog icon', () => {
    const nodes = toDataFrame({
      name: 'nodes',
      fields: [
        { name: 'id', values: ['store', 'web'] },
        { name: 'resourceType', values: ['Storage account', ''] },
        { name: 'typeIcon', values: ['database', ''] },
      ],
    });
    const { nodes: parsed } = parseFrames([nodes]);
    expect(parsed[0]).toMatchObject({ resourceType: 'Storage account', typeIcon: 'database' });
    expect(parsed[1]).toMatchObject({ resourceType: undefined, typeIcon: undefined });
  });
});

describe('ofAnotherModel', () => {
  const frames = (modelId?: string) => [
    toDataFrame({ name: 'nodes', fields: [], meta: modelId ? { custom: { modelId } } : undefined }),
  ];

  it("says so when the graph is another model's than the dashboard asks for", () => {
    expect(ofAnotherModel(frames('/models/Shop'), '/models/payments')).toBe(true);
  });

  it('compares the IDs without regard to case, and takes an unknown side as the same model', () => {
    expect(ofAnotherModel(frames('/models/Shop'), '/MODELS/shop')).toBe(false);
    expect(ofAnotherModel(frames(), '/models/shop')).toBe(false);
    expect(ofAnotherModel(frames('/models/shop'), '')).toBe(false);
    expect(ofAnotherModel([], '/models/shop')).toBe(false);
  });
});
