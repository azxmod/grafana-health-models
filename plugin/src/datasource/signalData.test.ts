import { FieldType, LoadingState, ThresholdsMode, toDataFrame } from '@grafana/data';

import { nestedTarget, noteResponse, SignalQueryReply, withSignalConfig } from './signalData';

const thresholds = {
  mode: ThresholdsMode.Absolute,
  steps: [
    { value: -Infinity, color: '#73BF69' },
    { value: 5, color: '#FFBF00' },
    { value: 20, color: '#F2495C' },
  ],
};

describe('nestedTarget', () => {
  it('takes the signal query under the panel target refId and datasource', () => {
    const reply: SignalQueryReply = {
      title: 'Errors',
      datasource: { type: 'testdata', uid: 'td' },
      query: { scenarioId: 'random_walk' },
    };
    expect(nestedTarget(reply, 'A')).toEqual({ scenarioId: 'random_walk', refId: 'A', datasource: reply.datasource });
  });

  it('asks Prometheus for a range, unless the query says otherwise', () => {
    const prom = { uid: 'p', type: 'prometheus' };
    expect(nestedTarget({ title: 't', datasource: prom, query: { expr: 'up' } }, 'A').range).toBe(true);
    expect(
      nestedTarget({ title: 't', datasource: prom, query: { expr: 'up', instant: true } }, 'A').range
    ).toBeUndefined();
  });
});

describe('withSignalConfig', () => {
  const frames = [
    toDataFrame({
      fields: [
        { name: 'Time', type: FieldType.time, values: [1, 2] },
        { name: 'Value', type: FieldType.number, values: [1, 30], config: { displayName: 'x' } },
      ],
    }),
  ];

  it('puts the signal name, unit and thresholds on number fields only, keeping the rest of their config', () => {
    const [frame] = withSignalConfig(frames, { title: 't', unit: 'percent', thresholds });
    expect(frame.fields[0].config.thresholds).toBeUndefined();
    expect(frame.fields[1].config).toMatchObject({
      displayName: 't',
      unit: 'percent',
      thresholds,
      color: { mode: 'thresholds' },
    });
  });

  it('leaves the unit alone when the signal has none', () => {
    const [frame] = withSignalConfig(frames, { title: 't', thresholds });
    expect(frame.fields[1].config.unit).toBeUndefined();
  });
});

describe('noteResponse', () => {
  it('is a series with no value, named by the note', () => {
    const res = noteResponse('A', 'not charted: no Prometheus datasource');
    expect(res.state).toBe(LoadingState.Done);
    expect(res.data[0].length).toBe(1);
    expect(res.data[0].fields[1].config.displayNameFromDS).toBe('not charted: no Prometheus datasource');
    expect(res.data[0].fields[1].values).toEqual([null]);
    expect(res.data[0].meta.notices).toEqual([{ severity: 'info', text: 'not charted: no Prometheus datasource' }]);
  });
});
