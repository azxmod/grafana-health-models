import React, { useCallback, useState } from 'react';
import { Drawer } from '@grafana/ui';

import { DiscardConfirm } from '../DiscardConfirm';
import { DrawerTitle } from '../DrawerTitle';
import { MaintenanceForm } from './MaintenanceForm';
import { MaintenanceWindow } from './maintenanceResource';

interface Props {
  /** The upcoming window to edit; none: schedule a new one. */
  window?: MaintenanceWindow;
  initialModel?: string;
  initialEntity?: string;
  onSaved: (w: MaintenanceWindow, edited: boolean) => void;
  onClose: () => void;
  onDirty?: (dirty: boolean) => void;
}

/**
 * Schedule maintenance or Edit maintenance: the form in a drawer, opened from the Maintenance page and the model page.
 * A click outside never closes it; the close button, Esc and Cancel do, and once anything is filled in or changed they
 * ask first (Discard, Keep editing). After Schedule or Save it closes.
 */
export function MaintenanceDrawer({ window: editing, initialModel, initialEntity, onSaved, onClose, onDirty }: Props) {
  const [dirty, setDirty] = useState(false);
  const [asking, setAsking] = useState(false);
  const flag = useCallback(
    (d: boolean) => {
      setDirty(d);
      onDirty?.(d);
    },
    [onDirty]
  );
  const close = () => (dirty ? setAsking(true) : onClose());
  return (
    <Drawer
      title={<DrawerTitle icon="wrench" title={editing ? 'Edit maintenance' : 'Schedule maintenance'} />}
      size="md"
      closeOnMaskClick={false}
      onClose={close}
    >
      <MaintenanceForm
        window={editing}
        initialModel={initialModel}
        initialEntity={initialEntity}
        onSaved={onSaved}
        onCancel={close}
        onDirty={flag}
      />
      <DiscardConfirm
        isOpen={asking}
        body="Discard what you entered?"
        onDiscard={() => {
          setAsking(false);
          onClose();
        }}
        onKeep={() => setAsking(false)}
      />
    </Drawer>
  );
}
