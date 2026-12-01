import React, { useCallback, useState } from 'react';
import { useLocation, useNavigate, useSearchParams } from 'react-router-dom';

import { DiscardConfirm } from './DiscardConfirm';

/**
 * A drawer over a list, carried by a URL parameter (`?model=<id>`, `?team=<id>`): the list stays mounted, so the
 * drawer's ID is read from the URL and changed through this hook.
 *
 * - Opening from the list pushes the URL and marks the entry (`state[stateKey]`), so closing goes Back; switching to
 *   another ID replaces it; a link that opened the page with the parameter has no entry to go back to, and closing
 *   replaces it.
 * - `request(id)` is what the list's links and the drawer's Close call (`undefined` closes): when a box holds unsaved
 *   changes (`setDirty(true)`) it asks first, with the returned `confirm` element (Discard, Keep editing). Asking for
 *   the open ID again does nothing, except that it clears `clear`'s parameters (the plain drawer).
 * - `go(id)` changes without asking.
 */
export function useDrawerParam(param: string, stateKey: string, what: string, clear: string[] = []) {
  const [params, setParams] = useSearchParams();
  const location = useLocation();
  const navigate = useNavigate();
  const pushed = !!(location.state as Record<string, boolean> | null)?.[stateKey];
  const open = params.get(param) || undefined;
  const [dirty, setDirty] = useState(false);
  // What the viewer asked for while a box holds unsaved changes: another ID, or '' to close
  const [asked, setAsked] = useState<string>();
  const go = useCallback(
    (id?: string) => {
      const next = new URLSearchParams(params);
      clear.forEach((k) => next.delete(k));
      if (id) {
        next.set(param, id);
      } else {
        next.delete(param);
      }
      if (!id && pushed) {
        navigate(-1);
        return;
      }
      setParams(next, { replace: !!open || !id, state: id && (pushed || !open) ? { [stateKey]: true } : undefined });
    },
    // `clear` is a fixed list per page
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [params, setParams, open, pushed, navigate, param, stateKey]
  );
  const request = useCallback(
    (id?: string) => {
      if (id === open) {
        if (id && clear.some((k) => params.has(k))) {
          go(id);
        }
        return;
      }
      if (dirty) {
        setAsked(id ?? '');
      } else {
        go(id);
      }
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [dirty, go, open, params]
  );
  const confirm = (
    <DiscardConfirm
      isOpen={asked !== undefined}
      what={what}
      onDiscard={() => {
        const id = asked || undefined;
        setAsked(undefined);
        setDirty(false);
        go(id);
      }}
      onKeep={() => setAsked(undefined)}
    />
  );
  return { open, params, setParams, location, request, go, setDirty, confirm };
}
