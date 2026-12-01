import { useEffect, useRef, useState } from 'react';
import { FADE_FALLBACK_MS, FADE_IN_MS, FADE_OUT_MS } from '../fade';
import { reducedMotion } from '../useTween';

/**
 * The fade of the graph's content (cards, links, outlines) between model pages: out when the page leaves for another
 * model's (`leave`), in when it arrives from one (`fadeIn`, once the graph is laid out), the view where it is.
 * `onFadedIn` says the arrival is done: by the end of the fade, or by the fallback for a graph that never lays out.
 */
export function useGraphFade(fadeIn: boolean | undefined, laidOut: boolean, onFadedIn?: () => void) {
  const [leaving, setLeaving] = useState(false);
  const leaveTimer = useRef<number | undefined>(undefined);
  useEffect(() => () => window.clearTimeout(leaveTimer.current), []);
  const [arrived, setArrived] = useState(!fadeIn || reducedMotion());
  // Done once, by the end of the fade or the fallback
  const fadedIn = useRef(false);
  const finishFade = () => {
    if (!fadedIn.current) {
      fadedIn.current = true;
      setArrived(true);
      onFadedIn?.();
    }
  };
  useEffect(() => {
    if (!fadeIn || !laidOut) {
      return;
    }
    // (a frame after the first draw at opacity 0, so the transition runs)
    const frame = requestAnimationFrame(() => setArrived(true));
    const done = window.setTimeout(finishFade, reducedMotion() ? 0 : FADE_IN_MS + 50);
    return () => {
      cancelAnimationFrame(frame);
      window.clearTimeout(done);
    };
    // once, when the graph is laid out
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [fadeIn, laidOut]);
  // A graph that never lays out (an error, too large) still ends the arrival: what shows, shows, and the page's state clears
  useEffect(() => {
    if (!fadeIn) {
      return;
    }
    const timer = window.setTimeout(finishFade, FADE_FALLBACK_MS);
    return () => window.clearTimeout(timer);
    // once, when it arrives
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [fadeIn]);
  const fadeStyle = {
    opacity: leaving || !arrived ? 0 : 1,
    transition: leaving
      ? `opacity ${FADE_OUT_MS}ms ease-in`
      : arrived && fadeIn
        ? `opacity ${FADE_IN_MS}ms ease-out`
        : undefined,
  };
  /** Fades out, then runs `change` (the page changes); an answer of `false` says it did not, and the graph comes back. */
  const leave = (change: () => void | boolean | Promise<void | boolean>) => {
    setLeaving(true);
    leaveTimer.current = window.setTimeout(
      () => void Promise.resolve(change()).then((answer) => answer === false && setLeaving(false)),
      FADE_OUT_MS
    );
  };
  return { leaving, fadeStyle, leave };
}
