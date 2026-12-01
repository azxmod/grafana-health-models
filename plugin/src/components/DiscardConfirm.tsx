import React from 'react';
import { ConfirmModal } from '@grafana/ui';

interface Props {
  isOpen: boolean;
  /** What holds the changes ("model", "drawer"): "This <what> has changes that are not saved yet. Discard them?" */
  what?: string;
  /** The question instead, when a place words it its own way. */
  body?: string;
  onDiscard: () => void;
  onKeep: () => void;
}

/** The question every place with unsaved changes asks before they are lost: Discard or Keep editing. */
export function DiscardConfirm({ isOpen, what = 'page', body, onDiscard, onKeep }: Props) {
  return (
    <ConfirmModal
      isOpen={isOpen}
      title="Unsaved changes"
      body={body ?? `This ${what} has changes that are not saved yet. Discard them?`}
      confirmText="Discard"
      dismissText="Keep editing"
      onConfirm={onDiscard}
      onDismiss={onKeep}
    />
  );
}
