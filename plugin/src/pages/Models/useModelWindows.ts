import { useEffect, useState } from 'react';

import { errorMessage } from '../../backend';
import {
  formOf,
  hasModel,
  listWindows,
  MaintenanceWindow,
  updateWindow,
} from '../../components/maintenance/maintenanceResource';

/**
 * The maintenance windows of a model for its page: the list (read again when `reload` changes or after an action; the
 * windows read for another model are not shown), the drawer's state (scheduling on the model or one of its entities, or
 * editing a window that has not ended) and the row buttons' action with its busy flag and error.
 */
export function useModelWindows(id: string, reload: number) {
  const [windowsOf, setWindows] = useState<{ id: string; list: MaintenanceWindow[] }>();
  const windows = windowsOf?.id === id ? windowsOf.list : undefined;
  // The maintenance drawer: scheduling on this model (or one of its entities), or editing one of its windows that has not ended
  const [maintenance, setMaintenance] = useState<{ edit?: MaintenanceWindow; entity?: string }>();
  const [windowsRead, setWindowsRead] = useState(0);
  const [acting, setActing] = useState(false);
  const [actionError, setActionError] = useState<string>();
  // A maintenance row's button: runs it, then reads the windows again
  const act = async (run: () => Promise<unknown>) => {
    setActing(true);
    setActionError(undefined);
    try {
      await run();
    } catch (e) {
      setActionError(errorMessage(e));
    } finally {
      setActing(false);
      setWindowsRead((n) => n + 1);
    }
  };
  // This model leaves a window of several models: the edit drops its target (the same right and the same rev as any edit)
  const removeFromWindow = (w: MaintenanceWindow) => {
    const f = formOf(w);
    return act(() =>
      updateWindow(
        w.id,
        { ...f, targets: f.targets.filter((t) => t.modelId?.toLowerCase() !== id.toLowerCase()) },
        w.rev
      )
    );
  };
  useEffect(() => {
    listWindows().then(
      (ws) => setWindows({ id, list: ws.filter((w) => hasModel(w, id) && w.status !== 'deleted') }),
      () => setWindows({ id, list: [] })
    );
  }, [id, windowsRead, reload]);
  return {
    windows,
    maintenance,
    setMaintenance,
    acting,
    actionError,
    act,
    removeFromWindow,
    windowsChanged: () => setWindowsRead((n) => n + 1),
  };
}
