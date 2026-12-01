import { FieldType, toDataFrame } from '@grafana/data';

import type { Row } from '../Models/row';
import { bucketSegments, NO_HISTORY, sortTiles, stateRank, stripSegments } from './tiles';

const row = (name: string, state: string) => ({ status: { name, state } }) as Row;

describe('sortTiles', () => {
  it('puts the worst state first, then the name; a model that could not be read last', () => {
    const rows = [
      row('b', 'Healthy'),
      row('x', ''),
      row('a', 'Healthy'),
      row('d', 'Degraded'),
      row('u', 'Unhealthy'),
      row('k', 'Unknown'),
    ];
    expect(sortTiles(rows).map((r) => r.status.name)).toEqual(['u', 'd', 'k', 'a', 'b', 'x']);
    expect(stateRank('Unhealthy')).toBeLessThan(stateRank('Healthy'));
  });
});

const history = (times: number[], states: string[], historyFrom?: string) =>
  toDataFrame({
    fields: [
      { name: 'Time', type: FieldType.time, values: times },
      { name: 'State', type: FieldType.string, values: states },
    ],
    meta: historyFrom ? { custom: { historyFrom } } : undefined,
  });

describe('stripSegments', () => {
  it('turns the step series into segments, the last point only closing the range', () => {
    const segs = stripSegments([history([0, 100, 160, 400], ['Healthy', 'Unhealthy', 'Healthy', 'Healthy'])]);
    expect(segs).toEqual([
      { state: 'Healthy', from: 0, to: 100 },
      { state: 'Unhealthy', from: 100, to: 160 },
      { state: 'Healthy', from: 160, to: 400 },
    ]);
  });
  it('shows the part before the retention cut-off, and a stretch with no state, as No history', () => {
    const cut = Date.parse('2026-01-01T00:00:00Z');
    const f = history(
      [cut - 1000, cut + 1000, cut + 3000],
      ['Healthy', 'Degraded', 'Degraded'],
      new Date(cut).toISOString()
    );
    expect(stripSegments([f])).toEqual([
      { state: NO_HISTORY, from: cut - 1000, to: cut },
      { state: 'Healthy', from: cut, to: cut + 1000 },
      { state: 'Degraded', from: cut + 1000, to: cut + 3000 },
    ]);
    expect(stripSegments([history([0, 10, 20], ['', 'Healthy', 'Healthy'])])[0].state).toBe(NO_HISTORY);
  });
  it('merges equal neighbours across a cut and keeps a change at the right edge', () => {
    // Healthy then Healthy, the cut inside the first stretch: No history, then one Healthy up to the last change
    const f = history([0, 100, 200], ['Healthy', 'Healthy', 'Healthy'], new Date(50).toISOString());
    expect(stripSegments([f])).toEqual([
      { state: NO_HISTORY, from: 0, to: 50 },
      { state: 'Healthy', from: 50, to: 200 },
    ]);
    // A change right before the end keeps its short last segment
    expect(stripSegments([history([0, 999, 1000], ['Healthy', 'Unhealthy', 'Unhealthy'])])).toEqual([
      { state: 'Healthy', from: 0, to: 999 },
      { state: 'Unhealthy', from: 999, to: 1000 },
    ]);
    // A cut at or after the end: all of it is No history
    expect(stripSegments([history([0, 100], ['Healthy', 'Healthy'], new Date(500).toISOString())])).toEqual([
      { state: NO_HISTORY, from: 0, to: 100 },
    ]);
  });
  it('is empty without a usable series', () => {
    expect(stripSegments([])).toEqual([]);
    expect(stripSegments([history([5], ['Healthy'])])).toEqual([]);
  });
});

describe('bucketSegments', () => {
  const seg = (state: string, from: number, to: number) => ({ state, from, to });
  it('has no gap: the segments follow one another over the whole range', () => {
    const out = bucketSegments([seg('Healthy', 0, 30), seg('Unhealthy', 30, 100)], 10);
    expect(out[0].from).toBe(0);
    expect(out[out.length - 1].to).toBe(100);
    out.slice(1).forEach((g, i) => expect(g.from).toBe(out[i].to));
    expect(out.map((g) => g.state)).toEqual(['Healthy', 'Unhealthy']);
  });

  it('draws the worst state where several fall in one bucket', () => {
    const out = bucketSegments([seg('Healthy', 0, 40), seg('Unhealthy', 40, 42), seg('Healthy', 42, 100)], 4);
    expect(out.map((g) => g.state)).toEqual(['Healthy', 'Unhealthy', 'Healthy']);
    expect(out[1]).toEqual({ state: 'Unhealthy', from: 25, to: 50 });
  });

  it('shows no history under any state', () => {
    const out = bucketSegments([seg(NO_HISTORY, 0, 50), seg('Healthy', 50, 100)], 10);
    expect(out.map((g) => g.state)).toEqual([NO_HISTORY, 'Healthy']);
  });
});
