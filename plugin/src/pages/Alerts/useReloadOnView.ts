import { useEffect, useRef } from 'react';

/**
 * Runs `reload` when the view changes (not on the first render). The Firing view lists the models whose status counted
 * alerts when it was read, the History view reads each model's alerts as it opens; a status read minutes ago (the
 * refresh interval, or off) would leave a model that began firing since in History and out of Firing. Reading the
 * statuses again at the switch makes both views of one moment.
 */
export function useReloadOnView(view: string, reload: () => void): void {
  const shown = useRef(view);
  useEffect(() => {
    if (shown.current !== view) {
      shown.current = view;
      reload();
    }
    // reload is the page's own, new at every render
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [view]);
}
