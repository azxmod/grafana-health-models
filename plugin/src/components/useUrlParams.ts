import { useCallback } from 'react';
import { useSearchParams } from 'react-router-dom';

import { withoutPage } from './paging';

/**
 * The list pages' URL parameters: `set(key, value)` writes one (an empty value removes it, so a default stays out of
 * the address) and `clear(keys)` removes several in one update. Both replace the history entry, as the filters do;
 * `push` makes a step of its own (a drawer opening), `alsoClear` removes other parameters in the same update. `resetPage` also drops `?page=`, for a filter or a view,
 * so the list starts at page 1.
 */
export function useUrlParams(resetPage = false) {
  const [params, setParams] = useSearchParams();
  const set = useCallback(
    (key: string, value?: string, { push = false, alsoClear = [] }: { push?: boolean; alsoClear?: string[] } = {}) =>
      setParams(
        (p) => {
          const next = resetPage ? withoutPage(p) : new URLSearchParams(p);
          if (value) {
            next.set(key, value);
          } else {
            next.delete(key);
          }
          alsoClear.forEach((k) => next.delete(k));
          return next;
        },
        { replace: !push }
      ),
    [setParams, resetPage]
  );
  const clear = useCallback(
    (keys: string[]) =>
      setParams(
        (p) => {
          const next = resetPage ? withoutPage(p) : new URLSearchParams(p);
          keys.forEach((k) => next.delete(k));
          return next;
        },
        { replace: true }
      ),
    [setParams, resetPage]
  );
  return { params, setParams, set, clear };
}
