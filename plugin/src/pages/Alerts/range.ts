import { dateTime, rangeUtil, TimeRange } from '@grafana/data';

/** The History view's default range: the last 24 hours. */
export const lastDay = (): TimeRange => rangeUtil.convertRawToRange({ from: 'now-24h', to: 'now' });

/** An epoch in the address: 10 digits are seconds, more are milliseconds; anything else is a relative or date text. */
const parseEnd = (v: string) =>
  /^\d{10}$/.test(v) ? dateTime(Number(v) * 1000) : /^\d{11,}$/.test(v) ? dateTime(Number(v)) : v;

/** The range the address names (`?from=now-6h&to=now`, or epoch milliseconds), or the last day when it names none or a bad one. */
export function parseRange(from?: string | null, to?: string | null): TimeRange {
  if (!from || !to) {
    return lastDay();
  }
  const range = rangeUtil.convertRawToRange({ from: parseEnd(from), to: parseEnd(to) });
  return range.from.isValid() && range.to.isValid() && range.from.isBefore(range.to) ? range : lastDay();
}

/** A range as address parameters: relative ends as they are ("now-6h"), absolute ones as epoch milliseconds. */
export function rangeParams(range: TimeRange): { from: string; to: string } {
  const text = (v: TimeRange['raw']['from']) => (typeof v === 'string' ? v : String(v.valueOf()));
  return { from: text(range.raw.from), to: text(range.raw.to) };
}
