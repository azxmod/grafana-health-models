import { FieldType, toDataFrame } from '@grafana/data';

import { decodeAlerts } from './decodeAlerts';

const model = { dsUid: 'ds', id: 'custom/shop', name: 'shop' };

describe('decodeAlerts', () => {
  it('reads every column of a history table for one model', () => {
    const frame = toDataFrame({
      fields: [
        { name: 'Fired', type: FieldType.time, values: [5000, 6000] },
        { name: 'Entity', values: ['Checkout', 'Search'] },
        { name: 'entityName', values: ['checkout', 'search'] },
        { name: 'Severity', values: ['Sev1', 'Sev3'] },
        { name: 'Incident', values: [7, null] },
        { name: 'Resolved', values: [0, 9000] },
        { name: 'Ending', values: ['', 'recovered'] },
      ],
    });
    const base = { dsUid: 'ds', modelId: 'custom/shop', modelName: 'shop' };
    expect(decodeAlerts([frame], () => model)).toEqual([
      {
        ...base,
        entity: 'Checkout',
        entityName: 'checkout',
        severity: 'Sev1',
        fired: 5000,
        incident: 7,
        resolved: 0,
        ending: undefined,
      },
      {
        ...base,
        entity: 'Search',
        entityName: 'search',
        severity: 'Sev3',
        fired: 6000,
        incident: 0,
        resolved: 9000,
        ending: 'recovered',
      },
    ]);
  });

  it('gives 0 and none for the columns an active-only table lacks', () => {
    const frame = toDataFrame({
      fields: [
        { name: 'Fired', values: [1] },
        { name: 'Entity', values: ['a'] },
      ],
    });
    const [alert] = decodeAlerts([frame], () => model);
    expect(alert).toMatchObject({ resolved: 0, ending: undefined, incident: 0, severity: '' });
  });

  it('leaves out the rows of a model nobody lists', () => {
    const frame = toDataFrame({
      fields: [
        { name: 'Entity', values: ['a', 'b'] },
        { name: 'modelId', values: ['m1', 'm2'] },
      ],
    });
    const out = decodeAlerts([frame], (id) => (id === 'm2' ? { ...model, id } : undefined));
    expect(out.map((a) => [a.modelId, a.entity])).toEqual([['m2', 'b']]);
  });

  it('reads several frames in order', () => {
    const frame = (entity: string) => toDataFrame({ fields: [{ name: 'Entity', values: [entity] }] });
    expect(decodeAlerts([frame('a'), frame('b')], () => model).map((a) => a.entity)).toEqual(['a', 'b']);
  });

  it('turns a null Ending into none, not the string null', () => {
    const frame = toDataFrame({
      fields: [
        { name: 'Entity', values: ['a', 'b'] },
        { name: 'Ending', values: [null, 'resolved'] },
      ],
    });
    expect(decodeAlerts([frame], () => model).map((a) => a.ending)).toEqual([undefined, 'resolved']);
  });
});
