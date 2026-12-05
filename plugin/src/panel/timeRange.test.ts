import { dateTime, TimeRange } from '@grafana/data';

import { shiftRange, urlRange, zoomOutRange } from './timeRange';

const HOUR = 3600 * 1000;
const T0 = Date.UTC(2026, 4, 4, 12);
const range = (from: number, to: number): TimeRange => ({
  from: dateTime(from),
  to: dateTime(to),
  raw: { from: dateTime(from), to: dateTime(to) },
});

describe('urlRange', () => {
  it('keeps relative ranges as they are', () => {
    const r = { from: dateTime(T0 - 6 * HOUR), to: dateTime(T0), raw: { from: 'now-6h', to: 'now' } };
    expect(urlRange(r)).toEqual({ from: 'now-6h', to: 'now' });
  });
  it('gives absolute ranges in epoch ms', () => {
    expect(urlRange(range(T0 - HOUR, T0))).toEqual({ from: String(T0 - HOUR), to: String(T0) });
  });
});

describe('shiftRange and zoomOutRange', () => {
  it('moves by half the range', () => {
    const back = shiftRange(range(T0 - 6 * HOUR, T0), -1);
    expect([back.from.valueOf(), back.to.valueOf()]).toEqual([T0 - 9 * HOUR, T0 - 3 * HOUR]);
    const forward = shiftRange(range(T0 - 6 * HOUR, T0), 1);
    expect(urlRange(forward)).toEqual({ from: String(T0 - 3 * HOUR), to: String(T0 + 3 * HOUR) });
  });
  it('zooms out to twice the range around its middle', () => {
    const out = zoomOutRange(range(T0 - 6 * HOUR, T0));
    expect([out.from.valueOf(), out.to.valueOf()]).toEqual([T0 - 9 * HOUR, T0 + 3 * HOUR]);
  });
});
