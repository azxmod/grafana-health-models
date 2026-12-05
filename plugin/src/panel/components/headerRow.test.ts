import { FieldType, toDataFrame } from '@grafana/data';

import { headerOf } from './headerRow';

const frame = (fields: Record<string, unknown[]>) =>
  toDataFrame({
    fields: Object.entries(fields).map(([name, values]) => ({
      name,
      values,
      type: typeof values[0] === 'number' ? FieldType.number : FieldType.string,
    })),
  });

describe('headerOf', () => {
  it('reads the header row', () => {
    expect(
      headerOf([
        frame({
          Name: ['Checkout'],
          State: ['Healthy'],
          Type: ['Commitment'],
          Objective: [99.5],
          Achieved: [98.99],
          Incidents: [6],
        }),
      ])
    ).toEqual({
      name: 'Checkout',
      state: 'Healthy',
      type: 'Commitment',
      objective: 99.5,
      achieved: 98.99,
      incidents: 6,
      modelId: undefined,
      entityName: undefined,
      nested: false,
      resourceUrl: undefined,
      nestedModel: undefined,
      icon: undefined,
      typeIcon: undefined,
      commitment: false,
      resources: false,
    });
  });

  it('leaves out what a plain entity has none of, and has none for no row', () => {
    const h = headerOf([frame({ Name: ['Storage'], State: ['Healthy'], Type: ['Storage account'], Incidents: [0] })]);
    expect(h).toMatchObject({ name: 'Storage', objective: undefined, achieved: undefined });
    expect(headerOf([])).toBeUndefined();
  });
});
