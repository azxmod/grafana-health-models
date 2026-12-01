import {
  filterRenders,
  modelName,
  outcomeBadge,
  renderSize,
  renderTimes,
  RenderRecord,
  RenderStats,
} from './rendering';
import { ModelStatus } from './status';

const rec = (outcome: string, at = '2026-11-02T10:00:00Z'): RenderRecord => ({
  at,
  model: '/m',
  entity: 'checkout',
  theme: 'dark',
  outcome,
  durationSeconds: 14.9,
  bytes: 61000,
});

describe('renderTimes', () => {
  const base: RenderStats = { renders: 0, lastHour: 0, medianSeconds: 0, p95Seconds: 0, failures: [], recent: [] };
  const now = Date.parse('2026-11-02T10:30:00Z');
  it('says what it has', () => {
    expect(renderTimes(base, now)).toBe('No image since Grafana started.');
    expect(renderTimes({ ...base, renders: 3, recent: [rec('error')] }, now)).toBe('0 images · 1 failed or canceled');
    expect(
      renderTimes(
        {
          ...base,
          renders: 13,
          lastHour: 12,
          medianSeconds: 8.26,
          p95Seconds: 15.2,
          recent: [rec('ok'), rec('error')],
        },
        now
      )
    ).toBe('12 images · median 8.3 s · 95th percentile 15 s · 1 failed or canceled');
  });
  it('counts only the failures of the last hour', () => {
    const old = rec('error', '2026-11-02T08:00:00Z');
    expect(renderTimes({ ...base, renders: 1, lastHour: 1, recent: [old] }, now)).not.toContain('failed');
  });
});

describe('filterRenders', () => {
  const all = [rec('ok'), rec('error'), rec('canceled')];
  it('keeps everything, or only the renders without an image', () => {
    expect(filterRenders(all, false)).toHaveLength(3);
    expect(filterRenders(all, true).map((r) => r.outcome)).toEqual(['error', 'canceled']);
  });
});

describe('outcomeBadge', () => {
  it('colors each outcome', () => {
    expect(outcomeBadge('ok')).toEqual({ text: 'ok', color: 'green' });
    expect(outcomeBadge('error').color).toBe('red');
    expect(outcomeBadge('canceled').color).toBe('blue');
  });
});

describe('modelName and renderSize', () => {
  it('falls back to the ID, and gives KB', () => {
    expect(modelName('/m', [{ id: '/m', name: 'Online shop' } as ModelStatus])).toBe('Online shop');
    expect(modelName('/x', [])).toBe('/x');
    expect(renderSize(61000)).toBe('60 KB');
    expect(renderSize(0)).toBe('0');
  });
});
