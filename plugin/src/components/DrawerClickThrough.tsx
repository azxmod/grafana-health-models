import React, { useEffect, useRef, useState } from 'react';

import { DiscardConfirm } from './DiscardConfirm';

// The events a drawer took: the drawer under it must not take the same click or key once the first has closed
const taken = new WeakSet<Event>();

/**
 * Put inside a Grafana `Drawer` whose list stays usable beside it. Grafana's drawer is modal: its mask takes the clicks,
 * so the list's links could not switch what the drawer shows. The rule is for the mask of the drawer that holds the
 * marker, not another drawer's opened over it (the maintenance drawer keeps its own).
 *
 * Only the topmost drawer takes outside clicks and Esc: one opened over another (the alert drawer over the model
 * drawer) closes alone, a click on the drawer below is outside it, and the one below stays. A drawer with something
 * opened over it that has no marker (the maintenance form) is not topmost, so its own rule rules.
 *
 * With the mask out of the way, a click outside the drawer is the drawer's to take, and `onOutside` is what it does
 * with it: close (the page asks first when something would be lost). The rows of the list behind (a click on one
 * switches the drawer to it, its buttons work), the drawer itself, and the pop-ups, dialogs and the Filters panel over it are not outside.
 *
 * A link or a tab outside goes to its page. While the drawer holds unsaved changes (`dirty`) that click is held and
 * asked about (Discard, Keep editing); Discard follows the link.
 *
 * The marker has `data-outside-ready` while the listeners are installed (the specs wait for it).
 */
export function DrawerClickThrough({ onOutside, dirty }: { onOutside?: () => void; dirty?: boolean }) {
  // The link or tab held while the question is open, and the click that follows it after Discard
  const [held, setHeld] = useState<Element>();
  const following = useRef(false);
  const marker = useRef<HTMLSpanElement>(null);
  useEffect(() => {
    if (!onOutside) {
      return;
    }
    const keep =
      '[role="dialog"], [role="listbox"], [role="menu"], [role="tooltip"], [data-testid="model-row"], [data-testid="team-row"], [data-testid="alert-row"], [data-testid="drawer-switcher"], [data-testid="filters-panel"]';
    // This drawer, and whether it is the topmost one (portals are appended in the order the drawers open)
    const own = () => marker.current?.closest('.rc-drawer') ?? null;
    const topmost = () => {
      const all = document.querySelectorAll('.rc-drawer');
      return all.length > 0 && all[all.length - 1] === own();
    };
    // Inside this drawer, or a row, pop-up or dialog that is not outside
    // (a drawer's own panel is a dialog too: another drawer's is outside)
    const kept = (target: Element) => {
      // A target already taken out of the page (a chosen option, whose list closed on the press) was in a pop-up
      if (!target.isConnected) {
        return true;
      }
      const hit = target.closest(keep);
      if (hit && !(hit.matches('[role="dialog"]') && hit.closest('.rc-drawer'))) {
        return true;
      }
      return !!own() && own()!.contains(target);
    };
    const click = (e: MouseEvent) => {
      const target = e.target as Element | null;
      if (following.current) {
        return;
      }
      // Another drawer over this one (the maintenance form) takes the clicks, and its pop-ups are not this one's business
      if (taken.has(e) || !topmost()) {
        return;
      }
      // A link or a tab goes to its page: that navigation replaces the drawer's URL, so closing (a step Back for a
      // drawer a row opened) must not run beside it
      const nav = target && !kept(target) ? target.closest('a[href], [role="tab"], [data-nav-link]') : null;
      if (nav && dirty) {
        e.preventDefault();
        e.stopPropagation();
        taken.add(e);
        setHeld(nav);
        return;
      }
      if (target && !kept(target) && !nav) {
        taken.add(e);
        onOutside();
      }
    };
    // Esc closes the drawer the same way, once: the key stops here, so Grafana's own Esc handling of the drawer does not
    // also close it (twice would go Back twice from a drawer a row opened). Not while a dialog (the unsaved changes
    // question) or another drawer is over it.
    const key = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || taken.has(e) || !topmost()) {
        return;
      }
      const over = Array.from(document.querySelectorAll('[role="dialog"]')).some((d) => !d.closest('.rc-drawer'));
      if (!over) {
        e.stopPropagation();
        taken.add(e);
        onOutside();
      }
    };
    // Capture, so a handler that stops the click does not hide it
    document.addEventListener('click', click, true);
    document.addEventListener('keydown', key, true);
    // The signal for the tests: the drawer takes outside clicks and Esc from now on
    const mark = marker.current;
    mark?.setAttribute('data-outside-ready', 'true');
    return () => {
      mark?.removeAttribute('data-outside-ready');
      document.removeEventListener('click', click, true);
      document.removeEventListener('keydown', key, true);
    };
  }, [onOutside, dirty]);
  return (
    <>
      <style>
        {'.rc-drawer:has([data-drawer-click-through]) > .rc-drawer-mask { pointer-events: none !important; }'}
      </style>
      <span data-drawer-click-through hidden ref={marker} />
      <DiscardConfirm
        isOpen={!!held}
        what="drawer"
        onDiscard={() => {
          const el = held as HTMLElement | undefined;
          setHeld(undefined);
          following.current = true;
          el?.click();
          following.current = false;
        }}
        onKeep={() => setHeld(undefined)}
      />
    </>
  );
}
