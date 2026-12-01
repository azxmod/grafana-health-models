import React from 'react';
import { IconName } from '@grafana/data';
import { Badge, BadgeColor, Tooltip } from '@grafana/ui';

/**
 * What an alert is now: firing, muted, acknowledged in Azure, or how it ended: Recovered (the entity got healthy),
 * Resolved manually (someone closed its card). Paused and Closed are an alert whose card was closed without a recovery
 * (its rule was paused; the rule was removed, Notifications were turned off, or Grafana lost the alert): the entity may
 * still fail.
 */
export type AlertStatus = 'Firing' | 'Muted' | 'Acknowledged' | 'Recovered' | 'Resolved manually' | 'Paused' | 'Closed';

/** Whether the status is an ending: the alert is over, or its card is. */
export const isEnded = (s: AlertStatus): boolean =>
  s === 'Recovered' || s === 'Resolved manually' || s === 'Paused' || s === 'Closed';

/** The status of an alert by how it ended: "recovered", "resolved" (manually), "paused", else Closed (removed, off, gone, ...). */
export const endedStatus = (ending: string): AlertStatus =>
  ending === 'recovered'
    ? 'Recovered'
    : ending === 'resolved'
      ? 'Resolved manually'
      : ending === 'paused'
        ? 'Paused'
        : 'Closed';

/**
 * The status from what is known of the alert: how the incident ended (the history's `ending`), else Recovered when it
 * has a resolved time, else how its card was closed (`ended`, the handle list's), then Muted, then Acknowledged, else Firing.
 */
export function alertStatus(a: {
  resolved?: boolean;
  ending?: string;
  ended?: string;
  muted?: boolean;
  acknowledged?: boolean;
}): AlertStatus {
  if (a.ending) {
    return endedStatus(a.ending);
  }
  if (a.resolved) {
    return 'Recovered';
  }
  if (a.ended) {
    return endedStatus(a.ended);
  }
  if (a.muted) {
    return 'Muted';
  }
  return a.acknowledged ? 'Acknowledged' : 'Firing';
}

const LOOK: Record<AlertStatus, { color: BadgeColor; icon: IconName }> = {
  Firing: { color: 'red', icon: 'bell' },
  Muted: { color: 'darkgrey', icon: 'bell-slash' },
  Acknowledged: { color: 'blue', icon: 'microsoft' },
  Recovered: { color: 'green', icon: 'check' },
  'Resolved manually': { color: 'purple', icon: 'user' },
  Paused: { color: 'orange', icon: 'pause' },
  Closed: { color: 'darkgrey', icon: 'lock' },
};

/** The alert's status as a badge: the same in the alert drawer's title and in the Alerts lists' rows. */
export function AlertStatusBadge({ status }: { status: AlertStatus }) {
  const { color, icon } = LOOK[status];
  if (status === 'Acknowledged') {
    // Ack everywhere (the card's badge says it too); the hint has the full word
    return (
      <Tooltip content="Acknowledged in Azure">
        <span>
          <Badge color={color} icon={icon} text="Ack" />
        </span>
      </Tooltip>
    );
  }
  return <Badge color={color} icon={icon} text={status} />;
}
