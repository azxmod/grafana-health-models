import { FieldType, toDataFrame } from '@grafana/data';

import { objectiveRows, objectiveText } from './ObjectivesTable';

describe('objectives', () => {
  it('reads the commitments frame', () => {
    const frame = toDataFrame({
      fields: [
        { name: 'Commitment', type: FieldType.string, values: ['Checkout'] },
        { name: 'name', type: FieldType.string, values: ['checkout'] },
        { name: 'Health objective', type: FieldType.number, values: [99.5] },
        { name: 'Achieved', type: FieldType.number, values: [98.99] },
        { name: 'Degraded', type: FieldType.number, values: [3600] },
        { name: 'Unhealthy', type: FieldType.number, values: [60] },
        { name: 'Raised alerts', type: FieldType.number, values: [5] },
      ],
    });
    expect(objectiveRows(frame)).toEqual([
      {
        name: 'checkout',
        title: 'Checkout',
        objective: 99.5,
        achieved: 98.99,
        degraded: 3600,
        unhealthy: 60,
        incidents: 5,
      },
    ]);
    expect(objectiveRows(undefined)).toEqual([]);
  });

  it('says it as the cards do', () => {
    expect(objectiveText({ objective: 99.5, achieved: 98.99 })).toBe('98.99/99.50 %');
    expect(objectiveText({ objective: 99 })).toBe('99.00 %');
    expect(objectiveText({})).toBe('–');
  });
});
