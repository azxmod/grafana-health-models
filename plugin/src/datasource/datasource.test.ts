import { DataQueryRequest, DataSourceInstanceSettings, FieldType, ThresholdsMode, toDataFrame } from '@grafana/data';
import { firstValueFrom, lastValueFrom, of, throwError } from 'rxjs';

import { DataSource } from './datasource';
import { HealthModelQuery } from './types';

const mockSuperQuery = jest.fn();
const mockGetResource = jest.fn();
const mockNestedQuery = jest.fn();
const mockGet = jest.fn();

jest.mock('@grafana/runtime', () => {
  class DataSourceWithBackend {
    query(request: unknown) {
      return mockSuperQuery(request);
    }
    getResource(path: string, params: unknown) {
      return mockGetResource(path, params);
    }
  }
  return {
    DataSourceWithBackend,
    getTemplateSrv: () => ({ replace: (v: string) => v }),
    getDataSourceSrv: () => ({ get: mockGet }),
  };
});

const thresholds = {
  mode: ThresholdsMode.Absolute,
  steps: [
    { value: -Infinity, color: '#73BF69' },
    { value: 5, color: '#FFBF00' },
  ],
};

function request(targets: HealthModelQuery[]): DataQueryRequest<HealthModelQuery> {
  return { requestId: 'Q1', targets, scopedVars: {} } as unknown as DataQueryRequest<HealthModelQuery>;
}

const signalTarget: HealthModelQuery = {
  refId: 'A',
  queryType: 'signalData',
  modelId: 'custom/shop',
  entity: 'web',
  signal: 'errors',
};

describe('DataSource.query', () => {
  let ds: DataSource;
  beforeEach(() => {
    jest.resetAllMocks();
    mockGet.mockResolvedValue({ query: mockNestedQuery });
    ds = new DataSource({} as DataSourceInstanceSettings);
  });

  it('runs a signal with its own datasource there, with its unit and thresholds and a request of its own', async () => {
    mockGetResource.mockResolvedValue({
      title: 'Errors',
      datasource: { type: 'prometheus', uid: 'prom' },
      query: { expr: 'up' },
      unit: 'percent',
      thresholds,
    });
    mockNestedQuery.mockReturnValue(
      of({
        data: [
          toDataFrame({
            fields: [
              { name: 'Time', type: FieldType.time, values: [1] },
              { name: 'Value', type: FieldType.number, values: [3] },
            ],
          }),
        ],
      })
    );
    const res = await firstValueFrom(ds.query(request([signalTarget])));
    expect(mockGetResource).toHaveBeenCalledWith('signal-query', {
      modelId: 'custom/shop',
      entity: 'web',
      signal: 'errors',
    });
    expect(mockGet).toHaveBeenCalledWith({ type: 'prometheus', uid: 'prom' });
    const sent = mockNestedQuery.mock.calls[0][0];
    expect(sent.requestId).toBe('Q1_A');
    expect(sent.targets).toEqual([
      { expr: 'up', refId: 'A', datasource: { type: 'prometheus', uid: 'prom' }, range: true },
    ]);
    expect(res.data[0].fields[1].config).toMatchObject({ unit: 'percent', thresholds });
    expect(mockSuperQuery).not.toHaveBeenCalled();
  });

  it('puts the recorded values next to the datasource line when the reply says so', async () => {
    mockGetResource.mockResolvedValue({
      title: 'Latency',
      datasource: { type: 'prometheus', uid: 'prom' },
      query: { expr: 'up' },
      recorded: true,
    });
    const frame = (name: string) =>
      toDataFrame({
        name,
        fields: [
          { name: 'Time', type: FieldType.time, values: [1] },
          { name: 'Value', type: FieldType.number, values: [3] },
        ],
      });
    mockNestedQuery.mockReturnValue(of({ data: [frame('live')] }));
    // The backend's answer for a signal with no recorded values is one row with no value: not drawn next to the line
    const note = toDataFrame({
      name: 'note',
      fields: [
        { name: 'Time', type: FieldType.time, values: [1] },
        { name: 'Value', type: FieldType.number, values: [null] },
      ],
    });
    mockSuperQuery.mockReturnValue(of({ data: [frame('recorded'), note] }));
    const res = await firstValueFrom(ds.query(request([signalTarget])));
    expect(res.data.map((f) => f.name)).toEqual(['live', 'recorded']);
    expect(mockSuperQuery.mock.calls[0][0]).toMatchObject({
      requestId: 'Q1_A_recorded',
      targets: [{ ...signalTarget, refId: 'A_recorded' }],
    });

    // The recorded stream failing leaves the live line
    mockSuperQuery.mockReturnValue(throwError(() => new Error('down')));
    const only = await firstValueFrom(ds.query(request([signalTarget])));
    expect(only.data.map((f) => f.name)).toEqual(['live']);
  });

  it('gives a timeline signal row the points of its live line, read from its datasource', async () => {
    const row = toDataFrame({
      name: 'p95',
      fields: [{ name: 'Time', type: FieldType.time, values: [1] }],
      meta: { custom: { live: { datasource: { type: 'prometheus', uid: 'prom' }, query: { expr: 'up' } } } },
    });
    const plain = toDataFrame({ name: 'entity', fields: [{ name: 'Time', type: FieldType.time, values: [1] }] });
    mockSuperQuery.mockReturnValue(of({ data: [plain, row] }));
    mockNestedQuery.mockReturnValue(
      of({
        data: [
          toDataFrame({
            fields: [
              { name: 'Time', type: FieldType.time, values: [1, 2, 3] },
              { name: 'Value', type: FieldType.number, values: [5, null, 7] },
            ],
          }),
        ],
      })
    );
    const res = await firstValueFrom(ds.query(request([{ refId: 'A', queryType: 'entityTimeline', entity: 'web' }])));
    expect(res.data[0].meta?.custom?.livePoints).toBeUndefined();
    expect(res.data[1].meta?.custom?.livePoints).toEqual([
      [1, 5],
      [3, 7],
    ]);
    expect(res.data[1].meta?.custom?.live).toBeDefined();

    // A failing datasource leaves the row with no points
    mockNestedQuery.mockReturnValue(throwError(() => new Error('401')));
    const failed = await firstValueFrom(
      ds.query(request([{ refId: 'A', queryType: 'entityTimeline', entity: 'web' }]))
    );
    expect(failed.data[1].meta?.custom?.livePoints).toEqual([]);
  });

  it('sends a signal the source reads itself to the backend, as a request of its own', async () => {
    mockGetResource.mockResolvedValue({ title: 'Transactions', reads: true });
    mockSuperQuery.mockReturnValue(of({ data: [] }));
    await firstValueFrom(ds.query(request([signalTarget])));
    expect(mockSuperQuery).toHaveBeenCalledTimes(1);
    expect(mockSuperQuery.mock.calls[0][0]).toMatchObject({ requestId: 'Q1_A', targets: [signalTarget] });
  });

  it('shows the note of a signal with no chart as a series named by it', async () => {
    mockGetResource.mockResolvedValue({ title: 'p95', note: 'not charted: no Prometheus datasource' });
    const res = await firstValueFrom(ds.query(request([signalTarget])));
    expect(res.data[0].fields[1].config.displayNameFromDS).toBe('not charted: no Prometheus datasource');
    expect(mockSuperQuery).not.toHaveBeenCalled();
  });

  it('answers a failing resolution with an error for the target', async () => {
    mockGetResource.mockRejectedValue({ data: { message: 'entity "x" has no signal "errors"' } });
    const res = await firstValueFrom(ds.query(request([signalTarget])));
    expect(res.error).toMatchObject({ refId: 'A', message: 'entity "x" has no signal "errors"' });
  });

  it('sends every other query type to the backend only', async () => {
    mockSuperQuery.mockReturnValue(of({ data: [] }));
    const graph: HealthModelQuery = { refId: 'B', queryType: 'graph', modelId: 'custom/shop' };
    await lastValueFrom(ds.query(request([graph])));
    expect(mockGetResource).not.toHaveBeenCalled();
    expect(mockSuperQuery.mock.calls[0][0].targets).toEqual([graph]);
  });

  it('skips a signal target that is hidden or incomplete', async () => {
    mockSuperQuery.mockReturnValue(of({ data: [] }));
    const res = await lastValueFrom(
      ds.query(
        request([
          { ...signalTarget, signal: '' },
          { ...signalTarget, refId: 'C', hide: true },
        ])
      )
    ).catch(() => undefined);
    expect(res).toBeUndefined();
    expect(mockGetResource).not.toHaveBeenCalled();
  });
});
