import React from 'react';
import { Badge } from '@grafana/ui';

import { Delivery, deliveryStatus } from '../../teams';

/** "Working" or "Failing" of a destination's last delivery, the details in the tooltip; nothing before the first card. */
export function DeliveryBadge({ d }: { d?: Delivery }) {
  const status = deliveryStatus(d);
  return status ? (
    <Badge
      text={status.ok ? 'Working' : 'Failing'}
      color={status.ok ? 'green' : 'red'}
      icon="circle"
      tooltip={status.text}
    />
  ) : null;
}
