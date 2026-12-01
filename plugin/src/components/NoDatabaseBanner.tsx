import React, { useEffect, useState } from 'react';
import { Alert, TextLink } from '@grafana/ui';

import { configUrl } from '../routes';
import { getStateStatus } from '../settings';

/**
 * The banner of every app page while the plugin has no usable database: nothing is posted or saved then, and it says
 * why, with the way to the Database settings. Nothing while there is one.
 */
export function NoDatabaseBanner() {
  const [why, setWhy] = useState<string>();
  useEffect(() => {
    getStateStatus().then((s) => setWhy(s?.noDatabase));
  }, []);
  if (!why) {
    return null;
  }
  return (
    <div data-testid="no-database-banner">
      <Alert severity="error" title={`No database: ${why}`}>
        Nothing is posted or saved until AzX Health Models has its database.{' '}
        <TextLink href={configUrl('database')}>Open the Database settings</TextLink>
      </Alert>
    </div>
  );
}
