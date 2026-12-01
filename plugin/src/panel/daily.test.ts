import { toDataFrame } from '@grafana/data';

import { axisLabels, formatSeconds, isDaily, toDailyRows } from './daily';
import { DAY, dailyFrame } from './dailyFixture';

describe('toDailyRows', () => {
  test('a frame is a row with a cell per day', () => {
    const rows = toDailyRows([dailyFrame()]);
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({ entity: 'checkout', title: 'Checkout', state: 'Degraded' });
    expect(rows[0].days.map((d) => d.state)).toEqual(['Healthy', 'Unhealthy', 'Degraded']);
    expect(rows[0].days[1].seconds).toEqual({
      Healthy: 80000,
      Degraded: 0,
      Unhealthy: 6400,
      Unknown: 0,
      Maintenance: 3600,
    });
  });

  test('frames of other queries are no rows', () => {
    const f = dailyFrame();
    expect(toDailyRows([toDataFrame({ fields: [] })])).toEqual([]);
    expect(isDaily([f])).toBe(true);
    expect(isDaily([toDataFrame({ fields: [] })])).toBe(false);
    expect(isDaily(undefined)).toBe(false);
  });
});

describe('formatSeconds', () => {
  test.each([
    [0, '0 s'],
    [45, '45 s'],
    [60, '1 min'],
    [3600, '1 h'],
    [7500, '2 h 5 min'],
    [3599.6, '1 h'],
  ])('%s s is %s', (s, text) => expect(formatSeconds(s)).toBe(text));
});

describe('axisLabels', () => {
  const date = (t: number) => `d${t}`;
  test('a range that ends now reads N days ago … Today', () => {
    expect(axisLabels(0, 30 * DAY, true, date)).toEqual(['30 days ago', 'Today']);
  });
  test('another range reads its dates', () => {
    expect(axisLabels(0, 30 * DAY, false, date)).toEqual(['d0', `d${30 * DAY}`]);
  });
});
