import React from 'react';
import { Button } from '@grafana/ui';

import { canScheduleMaintenance } from '../../maintenance';

interface Props {
  /** The user's organization role (Grafana's config.bootData.user.orgRole). */
  role?: string;
  /** Switches the entity drawer to the maintenance form (EntityDrawer). */
  onClick: () => void;
}

/** The drawer's Schedule maintenance button: opens the form inside the drawer. Editors and Admins only. */
export function ScheduleMaintenance({ role, onClick }: Props) {
  if (!canScheduleMaintenance(role)) {
    return null;
  }
  return (
    <Button onClick={onClick} variant="secondary" size="sm" icon="wrench" fill="outline">
      Schedule maintenance
    </Button>
  );
}
