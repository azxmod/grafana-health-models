import { DataFrame } from '@grafana/data';

import { toState } from './data';
import { HealthState } from './types';
import { column, custom } from '../frames';

// The dailyStatus query's frames as the Daily status view's rows (pure, tested): one frame per entity, a row per day
// (pkg/datasource/history daily.go).

export interface DayCell {
  /** The day's start (ms) in the query's zone. */
  start: number;
  /** The worst state of the day. */
  state: HealthState;
  /** Seconds Healthy, Degraded, Unhealthy and Unknown, and in maintenance. */
  seconds: Record<'Healthy' | 'Degraded' | 'Unhealthy' | 'Unknown' | 'Maintenance', number>;
}

export interface DailyRow {
  entity: string;
  title: string;
  /** The entity's state now. */
  state: HealthState;
  days: DayCell[];
}

export const isDaily = (frames: DataFrame[] | undefined) => custom(frames?.[0]).row === 'daily';

/** The frames as rows, in the order the query returned them (graph order). */
export function toDailyRows(frames: DataFrame[]): DailyRow[] {
  return frames
    .filter((f) => custom(f).row === 'daily')
    .map((f) => {
      const meta = custom(f);
      const col = (name: string) => column(f, name);
      const day = col('Day');
      const worst = col('State');
      const seconds = (name: string) => col(name);
      const [h, d, u, k, m] = ['Healthy', 'Degraded', 'Unhealthy', 'Unknown', 'Maintenance'].map(seconds);
      const days: DayCell[] = day.map((t, i) => ({
        start: Number(t),
        state: toState(worst[i]),
        seconds: {
          Healthy: Number(h[i] ?? 0),
          Degraded: Number(d[i] ?? 0),
          Unhealthy: Number(u[i] ?? 0),
          Unknown: Number(k[i] ?? 0),
          Maintenance: Number(m[i] ?? 0),
        },
      }));
      return {
        entity: String(meta.entity ?? ''),
        title: String(meta.title ?? f.name ?? ''),
        state: toState(meta.state),
        days,
      };
    });
}

/** "2 h 5 min", "45 s": a duration in seconds as the tooltip shows it. */
export function formatSeconds(s: number): string {
  const total = Math.round(s);
  if (total < 60) {
    return `${total} s`;
  }
  const h = Math.floor(total / 3600);
  const min = Math.round((total % 3600) / 60);
  if (h === 0) {
    return `${min} min`;
  }
  return min === 0 ? `${h} h` : min === 60 ? `${h + 1} h` : `${h} h ${min} min`;
}

/** The axis' ends: "30 days ago" … "Today" for a range that ends now, else the dates. */
export function axisLabels(from: number, to: number, endsNow: boolean, date: (t: number) => string): [string, string] {
  const days = Math.round((to - from) / 86400000);
  return [endsNow && days > 0 ? `${days} days ago` : date(from), endsNow ? 'Today' : date(to)];
}
