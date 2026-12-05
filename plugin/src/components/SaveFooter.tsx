import React, { ReactNode } from 'react';
import { Button } from '@grafana/ui';

import { BoxFooter } from './BoxFooter';

interface Props {
  /** The box's last change, at the left. */
  change?: ReactNode;
  /** The note next to the button: `useSavedNote().status(changed)` ("Unsaved changes", then "Saved"). */
  status?: ReactNode;
  /** The button's text and accessible name. */
  label?: string;
  ariaLabel?: string;
  /** False: only the last change shows (a viewer who may not change the box). */
  canSave?: boolean;
  disabled: boolean;
  onSave: () => void;
}

/** The bottom row of a box that saves: the last change at the left, the status note and the secondary Save at the right. */
export function SaveFooter({ change, status, label = 'Save', ariaLabel, canSave = true, disabled, onSave }: Props) {
  return (
    <BoxFooter change={change}>
      {canSave && (
        <>
          {status}
          <Button variant="secondary" aria-label={ariaLabel} onClick={onSave} disabled={disabled}>
            {label}
          </Button>
        </>
      )}
    </BoxFooter>
  );
}
