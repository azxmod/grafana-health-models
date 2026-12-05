import { impactLabelAt, reducedImpact } from './impact';

describe('reducedImpact', () => {
  it('knows Limited and Suppressed only', () => {
    expect(reducedImpact('Limited')).toBe('Limited');
    expect(reducedImpact('Suppressed')).toBe('Suppressed');
    expect(reducedImpact('Standard')).toBeUndefined();
    expect(reducedImpact(undefined)).toBeUndefined();
  });
});

describe('impactLabelAt', () => {
  it('puts the label right of a long vertical last stretch, above the child', () => {
    expect(
      impactLabelAt([
        [10, 0],
        [50, 0],
        [50, 40],
      ])
    ).toEqual({ x: 54, y: 35 });
  });
  it('leaves it out when the stretch is short or not vertical', () => {
    expect(
      impactLabelAt([
        [50, 30],
        [50, 40],
      ])
    ).toBeUndefined();
    expect(
      impactLabelAt([
        [10, 40],
        [50, 40],
      ])
    ).toBeUndefined();
  });
});
