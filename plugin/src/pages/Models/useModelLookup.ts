import { useEffect, useState } from 'react';

/** How many times a model that is missing while a source failed is looked for again, and the wait before the first. */
export const LOOKUPS = 5;
export const LOOKUP_DELAY_MS = 2000;

export type LookupState = 'found' | 'reading' | 'retrying' | 'failed' | 'missing';

/**
 * What the model page knows about its model: the lists are still being read (`reading`), the model is not in them
 * because a source failed (`retrying`: asked again with a growing wait; `failed` once the tries are used up: the
 * sources' errors, never "doesn't exist"), or every source answered without it (`missing`, the only "doesn't exist").
 */
export function lookupState(a: {
  found: boolean;
  loaded: boolean;
  loading: boolean;
  pending: boolean;
  tries: number;
}): LookupState {
  if (a.found) {
    return 'found';
  }
  if (!a.loaded) {
    return 'reading';
  }
  if (a.pending) {
    return a.tries < LOOKUPS ? 'retrying' : 'failed';
  }
  return a.loading ? 'reading' : 'missing';
}

export function useModelLookup(a: {
  row: boolean;
  loaded: boolean;
  loading: boolean;
  pending: boolean;
  reloadNow: () => void;
  id: string;
}): { state: LookupState } {
  const [tries, setTries] = useState({ id: a.id, n: 0 });
  const n = tries.id === a.id ? tries.n : 0;
  const retry = a.loaded && !a.loading && a.pending && !a.row && n < LOOKUPS;
  useEffect(() => {
    if (!retry) {
      return;
    }
    const timer = window.setTimeout(
      () => {
        setTries({ id: a.id, n: n + 1 });
        a.reloadNow();
      },
      LOOKUP_DELAY_MS * (n + 1)
    );
    return () => window.clearTimeout(timer);
    // reloadNow is a new function each render: the timer restarts only when a read ends
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [retry, n, a.id]);
  return { state: lookupState({ found: a.row, loaded: a.loaded, loading: a.loading, pending: a.pending, tries: n }) };
}
