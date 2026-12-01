import React from 'react';
import { IconButton } from '@grafana/ui';

interface Props {
  /** Whether anything is collapsed: then the button expands all, else it collapses all. */
  anyCollapsed: boolean;
  onExpandAll: () => void;
  onCollapseAll: () => void;
}

/**
 * One button for expand all and collapse all, as Grafana's InteractiveTable header has it (ExpanderHeader): it
 * expands all while anything is collapsed, and collapses all once everything is open. Used by the timeline's tree and
 * the owner page's entity tree.
 */
export function ExpandAllButton({ anyCollapsed, onExpandAll, onCollapseAll }: Props) {
  return (
    <IconButton
      name={anyCollapsed ? 'table-expand-all' : 'table-collapse-all'}
      size="sm"
      variant="secondary"
      tooltip={anyCollapsed ? 'Expand all' : 'Collapse all'}
      onClick={anyCollapsed ? onExpandAll : onCollapseAll}
    />
  );
}
