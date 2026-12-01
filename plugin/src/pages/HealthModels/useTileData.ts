import { useCallback, useEffect, useRef, useState } from 'react';

import { queryDatasource } from '../../backend';
import type { Row } from '../Models/row';
import { Segment, stripSegments } from './tiles';

/** At most this many history queries run at once, across the page's effects. */
export const STRIP_CONCURRENCY = 4;
/**
 * A strip is read again no sooner than this after its last good read, whatever the page's refresh interval: it covers
 * 24 h, so a few minutes of age don't show. The state word and the alerts refresh with the page.
 */
export const STRIP_MIN_AGE_MS = 5 * 60_000;

/** A model's strip: its segments, or failed (no history to show; never an error on the page). */
export type Strip = { segments: Segment[] } | { failed: true };

let running = 0;
const waiting: Array<() => void> = [];

/** Runs fn when fewer than STRIP_CONCURRENCY limited calls are running. */
async function limited<T>(fn: () => Promise<T>): Promise<T> {
  while (running >= STRIP_CONCURRENCY) {
    await new Promise<void>((resolve) => waiting.push(resolve));
  }
  running++;
  try {
    return await fn();
  } finally {
    running--;
    waiting.shift()?.();
  }
}

/**
 * The tiles on screen, by key (an IntersectionObserver; every tile where there is none). A tile reports with
 * observe(key, element), element null when it goes.
 */
export function useVisibleTiles(): { visible: Set<string>; observe: (key: string, el: Element | null) => void } {
  const [visible, setVisible] = useState<Set<string>>(new Set());
  const observer = useRef<IntersectionObserver | undefined>(undefined);
  const known = useRef(new Map<Element, string>());
  const change = useCallback((key: string, on: boolean) => {
    setVisible((v) => {
      if (v.has(key) === on) {
        return v;
      }
      const next = new Set(v);
      if (on) {
        next.add(key);
      } else {
        next.delete(key);
      }
      return next;
    });
  }, []);
  useEffect(() => {
    if (typeof IntersectionObserver === 'undefined') {
      return;
    }
    const o = new IntersectionObserver((entries) =>
      entries.forEach((e) => {
        const key = known.current.get(e.target);
        if (key) {
          change(key, e.isIntersecting);
        }
      })
    );
    observer.current = o;
    known.current.forEach((_, el) => o.observe(el));
    return () => o.disconnect();
  }, [change]);
  const observe = useCallback(
    (key: string, el: Element | null) => {
      if (typeof IntersectionObserver === 'undefined') {
        change(key, el !== null);
        return;
      }
      if (el) {
        if (known.current.get(el) !== key) {
          known.current.set(el, key);
          observer.current?.observe(el);
        }
        return;
      }
      for (const [k, v] of [...known.current]) {
        if (v === key) {
          known.current.delete(k);
          observer.current?.unobserve(k);
        }
      }
      change(key, false);
    },
    [change]
  );
  return { visible, observe };
}

/**
 * The root entity's state over the last 24 h per model (the entityHistory query: one per model, the root entity is
 * named like the model), read for the tiles on screen, at most STRIP_CONCURRENCY at a time across the page, and again
 * on a reload once the last good read is STRIP_MIN_AGE_MS old (stamped when the read finishes). A failed read keeps the
 * strip there was; a model never read shows failed. Keyed by model ID.
 */
export function useStrips(rows: Row[], reload: number, visible: Set<string>): Record<string, Strip> {
  const [strips, setStrips] = useState<Record<string, Strip>>({});
  const readAt = useRef<Record<string, number>>({});
  const inFlight = useRef(new Set<string>());
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  const targets = rows.filter((r) => r.status.id && !r.status.error && visible.has(r.status.id));
  const key = targets.map((r) => `${r.dsUid}|${r.status.id}|${r.status.name}`).join('\n');
  useEffect(() => {
    let live = true;
    for (const r of targets) {
      const id = r.status.id;
      if (inFlight.current.has(id) || Date.now() - (readAt.current[id] ?? 0) < STRIP_MIN_AGE_MS) {
        continue;
      }
      void limited(async () => {
        // Dropped before it starts when the page moved on (the tile left the screen, the filters changed)
        if (!live || !mounted.current || inFlight.current.has(id)) {
          return;
        }
        inFlight.current.add(id);
        try {
          const frames = await queryDatasource(
            r.dsUid,
            { queryType: 'entityHistory', modelId: id, entity: r.status.name },
            { from: 'now-24h', to: 'now' },
            false
          );
          const segments = stripSegments(frames);
          if (segments.length) {
            readAt.current[id] = Date.now();
          }
          if (mounted.current) {
            setStrips((s) => (segments.length ? { ...s, [id]: { segments } } : keepOrFail(s, id)));
          }
        } catch {
          if (mounted.current) {
            setStrips((s) => keepOrFail(s, id));
          }
        } finally {
          inFlight.current.delete(id);
        }
      });
    }
    return () => {
      live = false;
    };
    // targets is what key says
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, reload]);
  return strips;
}

/** A failed read keeps the strip the model had; one never read is failed. */
function keepOrFail(s: Record<string, Strip>, id: string): Record<string, Strip> {
  return s[id] && 'segments' in s[id] ? s : { ...s, [id]: { failed: true } };
}
