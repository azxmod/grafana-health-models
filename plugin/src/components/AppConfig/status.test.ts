import { FieldType, toDataFrame } from '@grafana/data';

import { defaultModelOptions, ModelStatus, statusRows } from './status';

const model = (m: Partial<ModelStatus>): ModelStatus => ({
  name: 'm',
  id: '/m',
  type: 'Azure Monitor',
  commitments: 2,
  withAlerts: 3,
  error: '',
  state: 'Healthy',
  activeAlerts: 0,
  failingSignals: 0,
  alertsSource: '',
  alertsChoice: false,
  maintenanceWindows: 0,
  maintenanceUntil: 0,
  maintenanceModel: false,
  ...m,
});

describe('statusRows nested in', () => {
  it('reads how many models use a model, whether it is main and which', () => {
    const frame = toDataFrame({
      fields: [
        { name: 'Model', type: FieldType.string, values: ['lib', 'app'] },
        { name: 'id', type: FieldType.string, values: ['custom/lib', 'custom/app'] },
        { name: 'Nested in', type: FieldType.number, values: [2, 0] },
        { name: 'Main', type: FieldType.boolean, values: [false, true] },
        {
          name: 'Nested in names',
          type: FieldType.string,
          values: [
            '[{"model":"custom/a","name":"a","entities":["x"]},{"model":"custom/b","name":"b","entities":["y"]}]',
            '',
          ],
        },
      ],
    });
    const [lib, app] = statusRows(frame);
    expect(lib).toMatchObject({ usedBy: 2, main: false });
    expect(lib.usedByModels?.map((m) => m.name)).toEqual(['a', 'b']);
    expect(app).toMatchObject({ usedBy: 0, main: true, usedByModels: [] });
  });
});

describe('statusRows', () => {
  it('reads the modelStatus frame, a missing alert count as null', () => {
    const frame = toDataFrame({
      fields: [
        { name: 'Model', type: FieldType.string, values: ['shop', 'broken'] },
        { name: 'id', type: FieldType.string, values: ['/shop', ''] },
        { name: 'Type', type: FieldType.string, values: ['Custom', ''] },
        { name: 'Commitments', type: FieldType.number, values: [3, 0] },
        { name: 'Error', type: FieldType.string, values: ['', 'forbidden'] },
        { name: 'State', type: FieldType.string, values: ['Degraded', ''] },
        { name: 'Active alerts', type: FieldType.number, values: [2, null] },
        { name: 'Failing signals', type: FieldType.number, values: [2, 0] },
      ],
    });
    const [shop, broken] = statusRows(frame);
    expect(shop).toMatchObject({
      name: 'shop',
      type: 'Custom',
      failingSignals: 2,
      commitments: 3,
      state: 'Degraded',
      activeAlerts: 2,
    });
    expect(broken).toMatchObject({ error: 'forbidden', state: '', activeAlerts: null });
  });
});

describe('defaultModelOptions', () => {
  const none = { value: '', label: 'None' };
  const shop = model({ name: 'shop', id: '/models/shop' });
  const failed = model({ name: 'Azure health models', id: '', error: 'forbidden' });

  test('lists the models by name, not the rows of failed sources', () => {
    expect(defaultModelOptions([shop, failed], '/models/SHOP', undefined, none)).toEqual([
      none,
      { value: '/models/shop', label: 'shop' },
    ]);
  });

  test("keeps a saved model that isn't listed, named by its source, by its ID when no source owns it", () => {
    expect(defaultModelOptions(undefined, '/models/gone', undefined, none)).toEqual([
      none,
      { value: '/models/gone', label: 'Loading…' },
    ]);
    expect(defaultModelOptions([shop], '/models/gone', 'gone', none)[2]).toEqual({
      value: '/models/gone',
      label: 'gone (not visible to this datasource)',
    });
    for (const name of [undefined, '']) {
      expect(defaultModelOptions([shop], 'other/gone', name, none)[2]).toEqual({
        value: 'other/gone',
        label: 'other/gone (not visible to this datasource)',
      });
    }
  });
});
