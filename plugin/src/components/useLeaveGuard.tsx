import React, { useEffect, useRef, useState } from 'react';
import { locationService } from '@grafana/runtime';

import { DiscardConfirm } from './DiscardConfirm';

/** Where a blocked navigation was going. */
type Location = { pathname: string; search: string; hash: string };

/**
 * A page with a box that holds unsaved changes (`dirty`) asks before the viewer leaves it: an in-app navigation to
 * another page (a different path; a tab or filter change on the same page is not leaving) shows the drawers' dialog
 * (Discard, Keep editing), and a reload or closing the tab the browser's own. Render the returned element anywhere.
 */
export function useLeaveGuard(dirty: boolean, what: string) {
  const [asked, setAsked] = useState<Location>();
  // Has `data-armed` while the navigation block is installed: the signal the specs wait for
  const marker = useRef<HTMLSpanElement>(null);
  // True only while the navigation the viewer chose to discard for goes through
  const discarded = useRef(false);
  useEffect(() => {
    if (!dirty) {
      return;
    }
    const history = locationService.getHistory();
    const unblock = history.block((next: Location) => {
      if (discarded.current || next.pathname === history.location.pathname) {
        return;
      }
      setAsked(next);
      return false;
    });
    const ask = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener('beforeunload', ask);
    const mark = marker.current;
    mark?.setAttribute('data-armed', 'true');
    return () => {
      mark?.removeAttribute('data-armed');
      unblock();
      window.removeEventListener('beforeunload', ask);
    };
  }, [dirty]);
  return (
    <>
      <span hidden ref={marker} data-testid="leave-guard" />
      <DiscardConfirm
        isOpen={!!asked}
        what={what}
        onDiscard={() => {
          const to = asked;
          setAsked(undefined);
          if (to) {
            // The page stays mounted when the navigation goes to another model's page: the next edits ask again
            discarded.current = true;
            try {
              locationService.push(`${to.pathname}${to.search}${to.hash}`);
            } finally {
              discarded.current = false;
            }
          }
        }}
        onKeep={() => setAsked(undefined)}
      />
    </>
  );
}
