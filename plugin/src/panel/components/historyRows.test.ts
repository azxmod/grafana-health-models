import { FieldType, toDataFrame } from '@grafana/data';

import { changeClusters, marksByEntity, toRows } from './historyRows';

const frame = (name: string, row: string | undefined, points: Array<[number, string]>) =>
  toDataFrame({
    name,
    meta: row ? { custom: { row } } : undefined,
    fields: [
      { name: 'Time', type: FieldType.time, values: points.map((p) => p[0]) },
      { name: 'State', type: FieldType.string, values: points.map((p) => p[1]), config: { displayNameFromDS: name } },
    ],
  });

describe('toRows', () => {
  it('nests signals and dependencies under the entity and merges repeated states', () => {
    const rows = toRows(
      [
        frame('Checkout', 'entity', [
          [0, 'Healthy'],
          [50, 'Healthy'],
          [60, 'Degraded'],
        ]),
        frame('Signals', 'signals', [[0, 'Healthy']]),
        frame('Latency', 'signal', [[0, 'Healthy']]),
        frame('Orders API', 'child', [[0, 'Unhealthy']]),
      ],
      0,
      100
    );
    expect(rows.map((r) => [r.label, r.depth, rows.find((p) => p.key === r.parent)?.label])).toEqual([
      ['Checkout', 0, undefined],
      ['Signals', 1, 'Checkout'],
      ['Latency', 2, 'Signals'],
      // No Dependencies frame (a counting roll-up rule): a header row only
      ['Dependencies', 1, 'Checkout'],
      ['Orders API', 2, 'Dependencies'],
    ]);
    expect(rows[0].segments).toEqual([
      { from: 0, to: 60, state: 'Healthy' },
      { from: 60, to: 100, state: 'Degraded' },
    ]);
    expect(rows[3].segments).toEqual([]);
  });
});

describe('toRows nested signal', () => {
  it('opens the signal that carries the nested model into the nested entity', () => {
    const f = frame('Chat', 'signal', [[0, 'Healthy']]);
    f.meta = { custom: { row: 'signal', icon: 'HealthModel', nestedModel: 'custom/chat', nestedEntity: 'chat-top' } };
    const [row] = toRows([f], 0, 100);
    expect(row.nest).toEqual({ modelId: 'custom/chat', entity: 'chat-top' });
    // a plain signal opens nothing
    expect(toRows([frame('Latency', 'signal', [[0, 'Healthy']])], 0, 100)[0].nest).toBeUndefined();
  });
});

describe('changeClusters', () => {
  it('counts changes too close together to see, and leaves single ones alone', () => {
    const clusters = changeClusters(
      [
        { from: 0, to: 40, state: 'Healthy' },
        { from: 40, to: 41, state: 'Unhealthy' },
        { from: 41, to: 80, state: 'Healthy' },
        { from: 80, to: 100, state: 'Degraded' },
      ],
      2
    );
    expect(clusters).toEqual([
      {
        at: 40.5,
        changes: [
          { at: 40, from: 'Healthy', to: 'Unhealthy' },
          { at: 41, from: 'Unhealthy', to: 'Healthy' },
        ],
      },
    ]);
  });
});

describe('signal values', () => {
  it('keeps a signal frame values and rules for its chart, inside the range', () => {
    const f = toDataFrame({
      name: 'Latency',
      meta: { custom: { row: 'signal', rules: { degraded: { operator: 'GreaterThan', threshold: 500 } } } },
      fields: [
        { name: 'Time', type: FieldType.time, values: [0, 50, 150] },
        { name: 'State', type: FieldType.string, values: ['Healthy', 'Degraded', 'Healthy'] },
        { name: 'Value', type: FieldType.number, values: [100, 600, 200] },
      ],
    });
    const [row] = toRows([f], 0, 100);
    expect(row.values).toEqual({
      points: [
        [0, 100, 'Healthy'],
        [50, 600, 'Degraded'],
      ],
      rules: { degraded: { operator: 'GreaterThan', threshold: 500 } },
    });
    expect(toRows([frame('Resource health', 'signal', [[0, 'Healthy']])], 0, 100)[0].values).toBeUndefined();
  });
});

describe('marksByEntity', () => {
  const annotations = [
    toDataFrame({
      fields: [
        { name: 'time', type: FieldType.time, values: [30, 10, 20] },
        { name: 'text', type: FieldType.string, values: ['later', 'earlier', 'other entity'] },
        {
          name: 'tags',
          type: FieldType.other,
          values: [['azx-entity:web', 'env=prod'], 'azx-entity:web,release', ['azx-entity:db']],
        },
      ],
    }),
    // Grafana's own annotations have no entity tag
    toDataFrame({
      fields: [
        { name: 'time', type: FieldType.time, values: [15] },
        { name: 'text', type: FieldType.string, values: ['untagged'] },
        { name: 'tags', type: FieldType.other, values: [[]] },
      ],
    }),
  ];

  it("keeps the entity's notes, oldest first, with their tags (array or comma-separated)", () => {
    expect(marksByEntity(annotations).get('web')).toEqual([
      { at: 10, text: 'earlier', tags: ['release'] },
      { at: 30, text: 'later', tags: ['env=prod'] },
    ]);
  });

  it('keeps the end of a region (a maintenance window) and none for a note on a moment', () => {
    const regions = [
      toDataFrame({
        fields: [
          { name: 'time', type: FieldType.time, values: [10, 20] },
          { name: 'timeEnd', type: FieldType.time, values: [50, null] },
          { name: 'text', type: FieldType.string, values: ['Maintenance', 'note'] },
          { name: 'tags', type: FieldType.other, values: [['azx-entity:web', 'kind=maintenance'], ['azx-entity:web']] },
        ],
      }),
    ];
    expect(marksByEntity(regions).get('web')).toEqual([
      { at: 10, end: 50, text: 'Maintenance', tags: ['kind=maintenance'] },
      { at: 20, text: 'note', tags: [] },
    ]);
  });

  it('is empty without annotations', () => {
    expect(marksByEntity(undefined).size).toBe(0);
    expect(marksByEntity(annotations).get('nope')).toBeUndefined();
    expect([...marksByEntity(annotations).keys()].sort()).toEqual(['db', 'web']);
  });
});
