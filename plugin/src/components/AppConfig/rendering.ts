import { appResource, getResource } from '../../resource';

import { ModelStatus } from './status';

/** One finished render (resource GET rendering/stats; pkg/engine/rendering's Record). */
export interface RenderRecord {
  at: string;
  model: string;
  /** The entity the graph is focused on; '' for the whole graph. */
  entity: string;
  theme: string;
  outcome: string;
  durationSeconds: number;
  bytes: number;
  error?: string;
}

/** The last renders of this process (pkg/engine/rendering's Summary). */
export interface RenderStats {
  renders: number;
  lastHour: number;
  medianSeconds: number;
  p95Seconds: number;
  failures: RenderRecord[];
  /** Newest first, up to 100. */
  recent: RenderRecord[];
}

export function readRenderStats(): Promise<RenderStats> {
  return getResource<RenderStats>(appResource('rendering/stats'));
}

const seconds = (v: number) => (v < 1 ? `${Math.round(v * 1000)} ms` : `${v < 10 ? v.toFixed(1) : Math.round(v)} s`);

/** The last hour in words: "12 images · median 8.3 s · 95th percentile 15 s · 1 failed or canceled". */
export function renderTimes(s: RenderStats, now = Date.now()): string {
  if (!s.renders) {
    return 'No image since Grafana started.';
  }
  const failed = s.recent.filter((r) => r.outcome !== 'ok' && now - Date.parse(r.at) <= 3600_000).length;
  const parts = [`${s.lastHour} image${s.lastHour === 1 ? '' : 's'}`];
  if (s.lastHour) {
    parts.push(`median ${seconds(s.medianSeconds)}`, `95th percentile ${seconds(s.p95Seconds)}`);
  }
  if (failed) {
    parts.push(`${failed} failed or canceled`);
  }
  return parts.join(' · ');
}

/** The records the table lists: all, or only those without an image. */
export function filterRenders(records: RenderRecord[], failuresOnly: boolean): RenderRecord[] {
  return failuresOnly ? records.filter((r) => r.outcome !== 'ok') : records;
}

export type OutcomeColor = 'green' | 'red' | 'blue' | 'purple';

/** The outcome's badge: ok green, error red, canceled blue. */
export function outcomeBadge(outcome: string): { text: string; color: OutcomeColor } {
  switch (outcome) {
    case 'ok':
      return { text: 'ok', color: 'green' };
    case 'error':
      return { text: outcome, color: 'red' };
    case 'canceled':
      return { text: outcome, color: 'blue' };
    default:
      return { text: outcome, color: 'purple' };
  }
}

/** The model's name when the page knows it, else the ID the image carries. */
export function modelName(id: string, models?: ModelStatus[]): string {
  return models?.find((m) => m.id === id)?.name ?? id;
}

/** "61 KB", "9 KB"; "0" for none. */
export function renderSize(bytes: number): string {
  return bytes ? `${Math.max(1, Math.round(bytes / 1024))} KB` : '0';
}

/** The time of a time column: "85 ms", "14.9 s". */
export function renderSeconds(v: number): string {
  return v < 1 ? `${Math.round(v * 1000)} ms` : `${v.toFixed(1)} s`;
}
