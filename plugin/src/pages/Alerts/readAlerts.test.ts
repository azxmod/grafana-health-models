import { FieldType, toDataFrame } from '@grafana/data';

import { queryDatasource } from '../../backend';
import type { Row } from '../Models/row';
import { alertsFromTable, byDatasource, noticeLine, readAlerts } from './readAlerts';

jest.mock('../../backend', () => ({
  ...jest.requireActual('../../backend'),
  queryDatasource: jest.fn(),
}));

const row = (dsUid: string, id: string): Row => ({ dsUid, status: { id, name: id.toUpperCase() } }) as unknown as Row;

const table = (notices: string[] = []) => ({
  ...toDataFrame({
    fields: [
      { name: 'Fired', type: FieldType.time, values: [5000, 6000, 7000] },
      { name: 'Entity', values: ['Checkout', 'Search', 'Gone'] },
      { name: 'entityName', values: ['checkout', 'search', 'gone'] },
      { name: 'Severity', values: ['Sev1', 'Sev2', 'Sev3'] },
      { name: 'Resolved', values: [0, 9000, 0] },
      { name: 'Ending', values: ['', 'recovered', ''] },
      { name: 'Incident', values: [4, 0, 0] },
      { name: 'modelId', values: ['a', 'b', 'unlisted'] },
    ],
  }),
  meta: { notices: notices.map((text) => ({ severity: 2, text })) },
});

describe('the alerts page reads', () => {
  beforeEach(() => jest.mocked(queryDatasource).mockReset());

  it('asks once per datasource for all its models', async () => {
    jest.mocked(queryDatasource).mockResolvedValue([table() as never]);
    const rows = Array.from({ length: 33 }, (_, i) => row('ds1', `m${i}`));
    rows.push(row('ds2', 'x'));
    const groups = byDatasource(rows);
    expect([...groups.keys()]).toEqual(['ds1', 'ds2']);
    await Promise.all([...groups].map(([ds, rs]) => readAlerts(ds, rs, { from: 'now-24h', to: 'now' })));
    expect(queryDatasource).toHaveBeenCalledTimes(2);
    const [, query] = jest.mocked(queryDatasource).mock.calls[0];
    expect(query).toMatchObject({ queryType: 'alerts' });
    expect((query as { modelIds: string[] }).modelIds).toHaveLength(33);
    expect(query).not.toHaveProperty('modelId');
  });

  it('gives each row its model, and leaves out a model that is not listed', async () => {
    jest.mocked(queryDatasource).mockResolvedValue([table() as never]);
    const { alerts } = await readAlerts('ds', [row('ds', 'a'), row('ds', 'b')], { from: 'now-1h', to: 'now' });
    expect(alerts.map((x) => [x.modelId, x.modelName, x.entityName, x.resolved, x.ending, x.incident])).toEqual([
      ['a', 'A', 'checkout', 0, undefined, 4],
      ['b', 'B', 'search', 9000, 'recovered', 0],
    ]);
  });

  it('asks for one model with modelId, and its table (no modelId column) is all of that model', async () => {
    const f = toDataFrame({
      fields: [
        { name: 'Fired', type: FieldType.time, values: [5000] },
        { name: 'Entity', values: ['Checkout'] },
        { name: 'entityName', values: ['checkout'] },
        { name: 'Severity', values: ['Sev1'] },
      ],
    });
    jest.mocked(queryDatasource).mockResolvedValue([f as never]);
    const { alerts } = await readAlerts('ds', [row('ds', 'a')], { from: 'now-1h', to: 'now' }, true);
    const [, query] = jest.mocked(queryDatasource).mock.calls[0];
    expect(query).toMatchObject({ queryType: 'alerts', modelId: 'a', activeOnly: true });
    expect(query).not.toHaveProperty('modelIds');
    expect(alerts.map((x) => [x.modelId, x.modelName, x.entityName])).toEqual([['a', 'A', 'checkout']]);
  });

  it('says once what the datasources said, and one notice for a failed read instead of an error per model', async () => {
    jest
      .mocked(queryDatasource)
      .mockResolvedValueOnce([table(['Azure throttled the alert read; showing the list from 2 min ago']) as never]);
    jest
      .mocked(queryDatasource)
      .mockResolvedValueOnce([table(['Azure throttled the alert read; showing the list from 2 min ago']) as never]);
    jest.mocked(queryDatasource).mockRejectedValueOnce(new Error('boom'));
    const range = { from: 'now-1h', to: 'now' };
    const answers = await Promise.all(['d1', 'd2', 'd3'].map((d) => readAlerts(d, [row(d, 'a')], range)));
    expect(answers[2].alerts).toEqual([]);
    expect(noticeLine(answers)).toBe(
      'Azure throttled the alert read; showing the list from 2 min ago The alerts could not be read: boom'
    );
  });

  it('reads nothing from a table without a model column', () => {
    const f = toDataFrame({ fields: [{ name: 'Fired', type: FieldType.time, values: [1] }] });
    expect(alertsFromTable([f], new Map())).toEqual([]);
  });
});
