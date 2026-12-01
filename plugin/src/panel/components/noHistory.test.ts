import { DataFrame } from '@grafana/data';

import { historyFromOf, noHistoryBand } from './noHistory';

describe('noHistoryBand', () => {
  it('covers the range from its start to the cut-off', () => {
    expect(noHistoryBand(25, 0, 100)).toBe(0.25);
  });
  it('is all of the range when it ends before the cut-off', () => {
    expect(noHistoryBand(500, 0, 100)).toBe(1);
  });
  it('is none without a cut-off or when the range starts after it', () => {
    expect(noHistoryBand(undefined, 0, 100)).toBeUndefined();
    expect(noHistoryBand(0, 10, 100)).toBeUndefined();
    expect(noHistoryBand(10, 10, 100)).toBeUndefined();
  });
});

describe('historyFromOf', () => {
  it('reads meta.custom.historyFrom from the first frame that has it', () => {
    const f = { fields: [], meta: { custom: { historyFrom: '2026-10-02T12:00:00Z' } } } as unknown as DataFrame;
    expect(historyFromOf([{ fields: [] } as unknown as DataFrame, f])).toBe(Date.parse('2026-10-02T12:00:00Z'));
    expect(historyFromOf([{ fields: [] } as unknown as DataFrame])).toBeUndefined();
  });
});
