import { act, renderHook } from '@testing-library/react';

import { mix, mixView, TWEEN_MS, useTween } from './useTween';

describe('mix', () => {
  test('blends numbers and views', () => {
    expect(mix(10, 20, 0.5)).toBe(15);
    expect(mixView({ x: 0, y: 100, k: 1 }, { x: 100, y: 0, k: 2 }, 0.25)).toEqual({ x: 25, y: 75, k: 1.25 });
  });
});

describe('useTween', () => {
  const reduced = (on: boolean) => {
    window.matchMedia = ((q: string) => ({ matches: on && q.includes('reduce') })) as never;
  };
  beforeEach(() => jest.useFakeTimers());
  afterEach(() => {
    jest.useRealTimers();
    reduced(false);
  });

  test('is 1 at rest, starts at 0 for a new key and eases to 1 over TWEEN_MS', () => {
    reduced(false);
    const { result, rerender } = renderHook(({ key }) => useTween(key, true), { initialProps: { key: 'a' } });
    expect(result.current).toBe(1);
    rerender({ key: 'b' });
    expect(result.current).toBe(0);
    act(() => {
      jest.advanceTimersByTime(TWEEN_MS / 2);
    });
    // Ease in-out: halfway through the time is halfway through the way
    expect(result.current).toBeGreaterThan(0.3);
    expect(result.current).toBeLessThan(0.7);
    act(() => {
      jest.advanceTimersByTime(TWEEN_MS);
    });
    expect(result.current).toBe(1);
  });

  test('is instant when disabled or when the user prefers reduced motion', () => {
    reduced(false);
    const off = renderHook(({ key }) => useTween(key, false), { initialProps: { key: 'a' } });
    off.rerender({ key: 'b' });
    expect(off.result.current).toBe(1);
    reduced(true);
    const still = renderHook(({ key }) => useTween(key, true), { initialProps: { key: 'a' } });
    still.rerender({ key: 'b' });
    expect(still.result.current).toBe(1);
  });
});
