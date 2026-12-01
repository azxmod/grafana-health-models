import { useEffect, useState } from 'react';
import type { DataFrame } from '@grafana/data';
import { custom } from '../frames';

/**
 * A source whose models are read by a poll (Azure Monitor) tells when the poll last read the model: the graph frame's
 * meta.custom.readAt and the modelStatus column Read at, in ms (0 or absent: the source has no poll, or has not read
 * the model yet). The states shown are as old as that read.
 */

/** The backend turns a model's states Unknown when its last read is older than this (healthmodels.SnapshotStaleAfter). */
export const STALE_AFTER_MS = 10 * 60_000;

/** When the poll last read the model the graph frames are of (ms), undefined without one. */
export function readAtOf(series: DataFrame[]): number | undefined {
  const v = series.map((f) => custom(f).readAt).find((x) => typeof x === 'number');
  return typeof v === 'number' && v > 0 ? v : undefined;
}

/**
 * When the alerts the frames show are an older read (Azure throttled or failed and the datasource answered with the last
 * good list), the frame's meta.custom.alertsAgeSeconds says how old: "Alerts as of 2 min ago"; undefined for current ones.
 */
export function alertsNoteOf(series: DataFrame[]): string | undefined {
  const v = series.map((f) => custom(f).alertsAgeSeconds).find((x) => typeof x === 'number');
  return typeof v === 'number' && v > 0 ? `Alerts as of ${ageText(v * 1000)} ago` : undefined;
}

/** An age as short words: "12 s", "3 min", "2 h". */
export function ageText(ms: number): string {
  const s = Math.max(0, Math.round(ms / 1000));
  if (s < 60) {
    return `${s} s`;
  }
  if (s < 3600) {
    return `${Math.floor(s / 60)} min`;
  }
  return `${Math.floor(s / 3600)} h`;
}

/** What the page says of the states' age: "States as of 12 s ago", or that they are Unknown because the read is too old. */
export function readNote(readAt: number | undefined, now: number): { text: string; stale: boolean } | undefined {
  if (readAt === undefined) {
    return undefined;
  }
  const age = now - readAt;
  return age > STALE_AFTER_MS
    ? { text: `Not read for ${ageText(age)}: the states are Unknown`, stale: true }
    : { text: `States as of ${ageText(age)} ago`, stale: false };
}

/** The time now in ms, renewed every `every` ms while `on`. */
export function useNow(on: boolean, every = 5000): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!on) {
      return;
    }
    const t = setInterval(() => setNow(Date.now()), every);
    return () => clearInterval(t);
  }, [on, every]);
  return now;
}
