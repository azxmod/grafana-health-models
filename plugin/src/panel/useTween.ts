import { useEffect, useState } from 'react';

import { View } from './panzoom';

/** How long the graph takes to move to the newly picked entity. */
export const TWEEN_MS = 350;

const easeInOut = (t: number) => (t < 0.5 ? 2 * t * t : 1 - Math.pow(-2 * t + 2, 2) / 2);

/** Linear blend of two numbers, `p` 0 to 1. */
export const mix = (from: number, to: number, p: number) => from + (to - from) * p;

/** The view between two views, `p` 0 to 1. */
export const mixView = (from: View, to: View, p: number): View => ({
  x: mix(from.x, to.x, p),
  y: mix(from.y, to.y, p),
  k: mix(from.k, to.k, p),
});

export const reducedMotion = () =>
  typeof window !== 'undefined' && !!window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;

/**
 * Progress of a transition that starts when `key` changes: 0 on the render that sees the new key, then eased up to 1
 * over TWEEN_MS. 1 at rest, and at once when `enabled` is false or the user prefers reduced motion.
 */
export function useTween(key: string, enabled: boolean): number {
  const [st, setSt] = useState({ key, t: 1 });
  const start0 = enabled && !reducedMotion() ? 0 : 1;
  if (st.key !== key) {
    setSt({ key, t: start0 });
  }
  const running = st.t < 1;
  useEffect(() => {
    if (!running) {
      return;
    }
    const start = performance.now();
    let frame = 0;
    const step = (now: number) => {
      const t = Math.min(1, (now - start) / TWEEN_MS);
      setSt((s) => (s.key === st.key ? { ...s, t } : s));
      if (t < 1) {
        frame = requestAnimationFrame(step);
      }
    };
    frame = requestAnimationFrame(step);
    return () => cancelAnimationFrame(frame);
  }, [running, st.key]);
  // The render that sees the new key is already the first frame of the transition
  return easeInOut(st.key !== key ? start0 : st.t);
}
