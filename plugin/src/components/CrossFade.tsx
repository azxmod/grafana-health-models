import React, { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { css, keyframes } from '@emotion/css';

import { FADE_IN_MS, FADE_OUT_MS } from '../panel/fade';
import { reducedMotion } from '../panel/useTween';

const fadeIn = keyframes({ from: { opacity: 0 }, to: { opacity: 1 } });
const fadeOut = keyframes({ from: { opacity: 1 }, to: { opacity: 0 } });

// (min-width 0 all the way down, so a long name in the content can be cut with an ellipsis instead of wrapping)
const row = { display: 'inline-flex', alignItems: 'center', gap: 12, minWidth: 0, maxWidth: '100%' } as const;
const styles = {
  box: css({ ...row, position: 'relative' }),
  // The old content leaves over the new one's place, so nothing moves while they cross
  leaving: css({
    ...row,
    position: 'absolute',
    left: 0,
    top: 0,
    pointerEvents: 'none',
    animation: `${fadeOut} ${FADE_OUT_MS}ms ease-in forwards`,
  }),
  entering: css({ ...row, animation: `${fadeIn} ${FADE_IN_MS}ms ease-out` }),
  still: css(row),
};

// What leaves is a picture of the old content (its markup, without the test ids: the page has one title at a time)
const pictureOf = (el: HTMLElement) => el.innerHTML.replace(/ data-testid="[^"]*"/g, '');

/**
 * Content that crossfades when `id` changes: the old content fades out over the place of the new, which fades in
 * (FADE_OUT_MS and FADE_IN_MS, as the graph does between model pages); with prefers-reduced-motion it is replaced at
 * once. While `id` stays, changes of the children show as they are (a state that arrives does not fade).
 */
export function CrossFade({ id, children }: { id: string; children: React.ReactNode }) {
  const content = useRef<HTMLSpanElement>(null);
  // What the content looked like when it was last drawn, and for which id
  const drawn = useRef<{ id: string; html: string } | undefined>(undefined);
  const [leaving, setLeaving] = useState<string>();
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useLayoutEffect(() => {
    if (drawn.current && drawn.current.id !== id && !reducedMotion()) {
      setLeaving(drawn.current.html);
    }
    drawn.current = { id, html: content.current ? pictureOf(content.current) : '' };
    // (after every draw: the picture is of the latest content)
  });
  useEffect(() => {
    if (leaving === undefined) {
      return;
    }
    const timer = window.setTimeout(() => setLeaving(undefined), FADE_OUT_MS + 30);
    return () => window.clearTimeout(timer);
  }, [leaving]);
  const crossing = leaving !== undefined;
  return (
    <span className={styles.box}>
      {crossing && (
        <span
          className={styles.leaving}
          aria-hidden
          data-testid="crossfade-leaving"
          dangerouslySetInnerHTML={{ __html: leaving }}
        />
      )}
      <span ref={content} key={id} className={crossing ? styles.entering : styles.still}>
        {children}
      </span>
    </span>
  );
}
