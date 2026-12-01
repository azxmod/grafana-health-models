import { useCallback, useEffect, useRef, useState } from 'react';

import { Conflict, conflictOf, errorMessage } from '../backend';

/**
 * The save flow every box and drawer shares (docs/contributing/design/state-layout.md, "Edits at the same time"). A save sends the
 * revision of the document the page read; when another person saved first the resource answers 409 with the document as
 * it is now and who changed it (`Conflict`). `useSave` runs a save, tracks that it is running (`busy`) and keeps the
 * failure's message (`error`, which names who changed it for a 409). A 409 is also handed to `onConflict`, so the page
 * shows the other person's version while what was typed stays in the controls. The save itself (what is sent, which
 * revision) stays with the caller.
 */
export type SaveResult<T, C> = { ok: true; value: T } | { ok: false; error: string; conflict?: Conflict<C> };

export function useSave<C = unknown>(onConflict?: (current: C, conflict: Conflict<C>) => void) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();
  // The latest callback, so `run` keeps one identity
  const handler = useRef(onConflict);
  useEffect(() => {
    handler.current = onConflict;
  });
  const run = useCallback(async <T>(call: () => Promise<T>): Promise<SaveResult<T, C>> => {
    setBusy(true);
    setError(undefined);
    try {
      return { ok: true, value: await call() };
    } catch (e) {
      const conflict = conflictOf<C>(e);
      if (conflict) {
        handler.current?.(conflict.current, conflict);
      }
      const message = errorMessage(e);
      setError(message);
      return { ok: false, error: message, conflict };
    } finally {
      setBusy(false);
    }
  }, []);
  return { busy, setBusy, error, setError, run };
}

/** Runs a save and hands a 409's current document to `onConflict` before the error goes on (for the callers that throw). */
export async function withConflict<T, C>(call: () => Promise<T>, onConflict: (current: C) => void): Promise<T> {
  try {
    return await call();
  } catch (e) {
    const conflict = conflictOf<C>(e);
    if (conflict) {
      onConflict(conflict.current);
    }
    throw e;
  }
}
