import { dateTime } from '@grafana/data';

import { parseRange, rangeParams } from './range';

describe('parseRange', () => {
  test('a relative range in the address is the range', () => {
    const r = parseRange('now-6h', 'now');
    expect(r.raw).toEqual({ from: 'now-6h', to: 'now' });
    expect(Math.round((r.to.valueOf() - r.from.valueOf()) / 3_600_000)).toBe(6);
  });

  test('epoch milliseconds are an absolute range', () => {
    const r = parseRange('1700000000000', '1700003600000');
    expect(r.from.valueOf()).toBe(1700000000000);
    expect(r.to.valueOf()).toBe(1700003600000);
  });

  test('ten digits are epoch seconds', () => {
    const r = parseRange('1700000000', '1700003600');
    expect(r.from.valueOf()).toBe(1700000000000);
    expect(r.to.valueOf()).toBe(1700003600000);
  });

  test('nothing, half of it, or nonsense is the last 24 hours', () => {
    for (const [from, to] of [
      [undefined, undefined],
      ['now-6h', undefined],
      ['bad', 'now'],
      ['now', 'now-6h'],
    ]) {
      expect(parseRange(from, to).raw).toEqual({ from: 'now-24h', to: 'now' });
    }
  });
});

describe('rangeParams', () => {
  test('relative ends stay relative, absolute ones are epoch milliseconds', () => {
    expect(rangeParams(parseRange('now-6h', 'now'))).toEqual({ from: 'now-6h', to: 'now' });
    const abs = { from: dateTime(1700000000000), to: dateTime(1700003600000) };
    expect(rangeParams({ ...abs, raw: abs })).toEqual({ from: '1700000000000', to: '1700003600000' });
  });
});
