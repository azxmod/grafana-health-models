import { dateTime, DateTime, isDateTime, TimeRange } from '@grafana/data';

/**
 * The dashboard's time range from the entity drawer's picker. A panel can't reach the dashboard's scene objects, so
 * the drawer sets the range and the time zone through the URL (`from`, `to`, `timezone`), which v2 dashboards follow.
 */

/** A range's URL values: relative ones as they are ("now-6h"), absolute ones in epoch ms. */
export function urlRange(range: TimeRange): { from: string; to: string } {
  const value = (raw: DateTime | string, at: DateTime) =>
    isDateTime(raw) ? String(raw.valueOf()) : typeof raw === 'string' ? raw : String(at.valueOf());
  return { from: value(range.raw.from, range.from), to: value(range.raw.to, range.to) };
}

const absolute = (from: number, to: number): TimeRange => {
  const f = dateTime(from);
  const t = dateTime(to);
  return { from: f, to: t, raw: { from: f, to: t } };
};

/** The range moved back (-1) or forward (1) by half its length, like the dashboard's ‹‹ and ››. */
export function shiftRange(range: TimeRange, direction: -1 | 1): TimeRange {
  const from = range.from.valueOf();
  const to = range.to.valueOf();
  const step = ((to - from) / 2) * direction;
  return absolute(from + step, to + step);
}

/** The range zoomed out: twice as long around the same middle, like the dashboard's zoom out. */
export function zoomOutRange(range: TimeRange): TimeRange {
  const from = range.from.valueOf();
  const to = range.to.valueOf();
  const half = (to - from) / 2;
  return absolute(from - half, to + half);
}
