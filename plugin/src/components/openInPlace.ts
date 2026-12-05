import type { MouseEvent } from 'react';

/**
 * A link that opens in place: a plain click calls `open` instead of following the href; a modified click (Ctrl, Cmd,
 * Shift, Alt) or a middle click is left to the browser, so the link still opens in a new tab.
 */
export function openInPlace(open: () => void) {
  return (e: MouseEvent) => {
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) {
      return;
    }
    e.preventDefault();
    open();
  };
}
