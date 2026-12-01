import type { DataFrame } from '@grafana/data';

import { historyFromOf } from '../../panel/components/noHistory';
import type { Row } from '../Models/row';
import { column, hasColumn, strings } from '../../frames';

// The root page's pure parts (tested): the tiles' order and the state strip's segments from an entityHistory reply.

/** Health states worst first, for sorting. */
const SEVERITY: Record<string, number> = { Unhealthy: 0, Degraded: 1, Unknown: 2, Healthy: 3 };

/** A state's place in the order: a model that couldn't be read ('') comes after the healthy ones. */
export const stateRank = (state: string): number => SEVERITY[state] ?? (state ? 2 : 4);

/** The tiles' order: worst state first, then by name. */
export function sortTiles(rows: Row[]): Row[] {
  return [...rows].sort(
    (a, b) => stateRank(a.status.state) - stateRank(b.status.state) || a.status.name.localeCompare(b.status.name)
  );
}

/** The model lists' sortable columns (`?sort=`) and what each sorts by. */
export const MODEL_SORT_KEYS = ['model', 'state'] as const;
export const MODEL_SORT: Record<string, (r: Row) => string | number> = {
  model: (r) => r.status.name,
  state: (r) => stateRank(r.status.state),
};

/** A stretch of the strip: a health state, or NO_HISTORY for the part the source doesn't keep. Times in ms. */
export interface Segment {
  state: string;
  from: number;
  to: number;
}
export const NO_HISTORY = 'No history';

/**
 * The strip's segments from an entityHistory reply (a Time/State step series: the state at the start, each change, the
 * state at the end). The range is the frame's first and last time. The part before meta.custom.historyFrom, and a
 * stretch with no state, are NO_HISTORY segments; equal neighbours are merged. Empty: the reply has no usable series.
 */
export function stripSegments(frames: DataFrame[]): Segment[] {
  const frame = frames.find((f) => hasColumn(f, 'State'));
  const times = column(frame, 'Time').map(Number);
  const states = strings(frame, 'State');
  if (!frame || times.length < 2 || times[times.length - 1] <= times[0]) {
    return [];
  }
  const cut = historyFromOf(frames);
  const out: Segment[] = [];
  const push = (state: string, from: number, to: number) => {
    if (to <= from) {
      return;
    }
    const last = out[out.length - 1];
    if (last && last.state === state && last.to === from) {
      last.to = to;
    } else {
      out.push({ state, from, to });
    }
  };
  for (let i = 0; i < times.length - 1; i++) {
    const from = times[i];
    const to = times[i + 1];
    if (cut !== undefined && cut > from) {
      push(NO_HISTORY, from, Math.min(cut, to));
      push(states[i] || NO_HISTORY, Math.min(cut, to), to);
    } else {
      push(states[i] || NO_HISTORY, from, to);
    }
  }
  return out;
}

/** How bad a segment's state is, for the strip's buckets: a bucket shows its worst state. */
const WORST: Record<string, number> = { [NO_HISTORY]: 0, Healthy: 1, Unknown: 2, Degraded: 3, Unhealthy: 4 };

/**
 * The strip's segments as `buckets` equal parts of the range, each in the worst state that falls in it (a bucket is
 * about a pixel: several states inside one pixel draw the worst), neighbours of one state merged. The result has no
 * gap: the segments follow one another from the range's start to its end.
 */
export function bucketSegments(segments: Segment[], buckets: number): Segment[] {
  if (segments.length === 0 || buckets < 1) {
    return segments;
  }
  const start = segments[0].from;
  const end = segments[segments.length - 1].to;
  const size = (end - start) / buckets;
  const out: Segment[] = [];
  let at = 0;
  for (let b = 0; b < buckets; b++) {
    const from = start + b * size;
    const to = b === buckets - 1 ? end : from + size;
    // The segments from `at` on that overlap the bucket
    while (at < segments.length - 1 && segments[at].to <= from) {
      at++;
    }
    let worst = segments[at];
    for (let i = at; i < segments.length && segments[i].from < to; i++) {
      if ((WORST[segments[i].state] ?? 2) > (WORST[worst.state] ?? 2)) {
        worst = segments[i];
      }
    }
    const last = out[out.length - 1];
    if (last && last.state === worst.state) {
      last.to = to;
    } else {
      out.push({ state: worst.state, from, to });
    }
  }
  return out;
}
