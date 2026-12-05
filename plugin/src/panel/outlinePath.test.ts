import { Corner, outlinePath } from './outlinePath';

const box = (w: number, h: number): Corner[] => [
  [0, 0],
  [w, 0],
  [w, h],
  [0, h],
];

describe('outlinePath', () => {
  it('is one closed path with an arc on every corner of a stepped polygon', () => {
    const l: Corner[] = [
      [0, 0],
      [40, 0],
      [40, 20],
      [100, 20],
      [100, 50],
      [0, 50],
    ];
    const d = outlinePath(l, 8);
    expect(d.match(/M/g)).toHaveLength(1);
    expect(d.match(/Z/g)).toHaveLength(1);
    expect(d.match(/A/g)).toHaveLength(6);
  });

  it('sweeps right turns 1 and the inner corner of an L 0', () => {
    const l: Corner[] = [
      [0, 0],
      [40, 0],
      [40, 20],
      [100, 20],
      [100, 50],
      [0, 50],
    ];
    const sweeps = [...outlinePath(l, 8).matchAll(/A[\d.]+ [\d.]+ 0 0 (\d)/g)].map((m) => m[1]);
    expect(sweeps).toEqual(['1', '1', '0', '1', '1', '1']);
  });

  it('starts on the first side, rounding by the radius', () => {
    expect(outlinePath(box(100, 50), 10)).toBe(
      'M0 10A10 10 0 0 1 10 0L90 0A10 10 0 0 1 100 10L100 40A10 10 0 0 1 90 50L10 50A10 10 0 0 1 0 40Z'
    );
  });

  it('rounds a small shape by half its side at most', () => {
    expect(outlinePath(box(6, 100), 10)).toContain('A3 3');
  });

  it('is empty without a polygon', () => {
    expect(outlinePath([], 10)).toBe('');
  });
});
