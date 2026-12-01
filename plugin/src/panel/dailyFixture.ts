import { FieldType, toDataFrame } from '@grafana/data';

export const DAY = 86400000;
export const T = Date.parse('2026-11-01T00:00:00Z');

/** A dailyStatus frame (pkg/datasource/history daily.go) of three days for the tests. */
export const dailyFrame = (entity = 'checkout', maintenance = [0, 3600, 0]) =>
  toDataFrame({
    name: 'Checkout',
    meta: { custom: { row: 'daily', entity, title: 'Checkout', state: 'Degraded' } },
    fields: [
      { name: 'Day', type: FieldType.time, values: [T, T + DAY, T + 2 * DAY] },
      { name: 'State', type: FieldType.string, values: ['Healthy', 'Unhealthy', 'Degraded'] },
      { name: 'Healthy', type: FieldType.number, values: [86400, 80000, 0] },
      { name: 'Degraded', type: FieldType.number, values: [0, 0, 600] },
      { name: 'Unhealthy', type: FieldType.number, values: [0, 6400, 0] },
      { name: 'Unknown', type: FieldType.number, values: [0, 0, 0] },
      { name: 'Maintenance', type: FieldType.number, values: maintenance },
    ],
  });
