import { DataFrame } from '@grafana/data';

import { custom } from '../../frames';

// The "no history" band of the timeline views (pure, tested): the part of the range before the source's retention.
// The history queries set meta.custom.historyFrom (RFC 3339, pkg/datasource/history retention.go) when the range
// starts before it.

/** The oldest time the frames have history for, in ms, when one of them says so. */
export function historyFromOf(frames: DataFrame[]): number | undefined {
  for (const f of frames) {
    const v = custom(f).historyFrom;
    const t = typeof v === 'string' ? Date.parse(v) : NaN;
    if (!Number.isNaN(t)) {
      return t;
    }
  }
  return undefined;
}

/**
 * The band as a share of the range, from its start to the cut-off (all of it when the range ends before the
 * cut-off); undefined without a cut-off or when the range starts after it.
 */
export function noHistoryBand(cut: number | undefined, from: number, to: number): number | undefined {
  if (cut === undefined || to <= from || cut <= from) {
    return undefined;
  }
  return Math.min(1, (cut - from) / (to - from));
}
